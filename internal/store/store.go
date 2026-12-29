// Package store is the only place that talks to Postgres.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mehmetd7mir/installment-service/internal/installment"
)

// Store holds the connection pool.
type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping is used by /readyz.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// CreateOrder saves the order and its 4 installments in one transaction.
func (s *Store) CreateOrder(ctx context.Context, customerID string, amountCents int64, currency string, today time.Time) (installment.Order, error) {
	plan, err := installment.Plan(amountCents, today)
	if err != nil {
		return installment.Order{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return installment.Order{}, fmt.Errorf("begin: %w", err)
	}
	// no-op after Commit; undoes everything if we return early with an error
	defer func() { _ = tx.Rollback(ctx) }()

	// insert the order; RETURNING gives back the generated id and time
	// $1.. are placeholders, never build SQL from strings (SQL injection)
	order := installment.Order{
		CustomerID:  customerID,
		AmountCents: amountCents,
		Currency:    currency,
		Status:      installment.OrderActive,
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO orders (customer_id, amount_cents, currency, status)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		order.CustomerID, order.AmountCents, order.Currency, order.Status,
	).Scan(&order.ID, &order.CreatedAt)
	if err != nil {
		return installment.Order{}, fmt.Errorf("insert order: %w", err)
	}

	// insert the 4 installments in the same transaction
	for i := range plan {
		// the order id is known only now
		plan[i].OrderID = order.ID

		// $4::date: text -> date
		err = tx.QueryRow(ctx,
			`INSERT INTO installments (order_id, seq, amount_cents, due_date, status)
			 VALUES ($1, $2, $3, $4::date, $5)
			 RETURNING id`,
			plan[i].OrderID, plan[i].Seq, plan[i].AmountCents, plan[i].DueDate, plan[i].Status,
		).Scan(&plan[i].ID)
		if err != nil {
			return installment.Order{}, fmt.Errorf("insert installment %d: %w", plan[i].Seq, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return installment.Order{}, fmt.Errorf("commit: %w", err)
	}

	order.Installments = plan
	return order, nil
}

// GetOrder returns one order with its installments, or installment.ErrNotFound.
func (s *Store) GetOrder(ctx context.Context, id string) (installment.Order, error) {
	var order installment.Order
	err := s.pool.QueryRow(ctx,
		`SELECT id, customer_id, amount_cents, currency, status, created_at
		 FROM orders WHERE id = $1`, id,
	).Scan(&order.ID, &order.CustomerID, &order.AmountCents, &order.Currency, &order.Status, &order.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return installment.Order{}, installment.ErrNotFound
	}
	if err != nil {
		return installment.Order{}, fmt.Errorf("select order: %w", err)
	}

	byOrder, err := s.installmentsFor(ctx, []string{order.ID})
	if err != nil {
		return installment.Order{}, err
	}
	order.Installments = byOrder[order.ID]
	return order, nil
}

// ListOrdersByCustomer returns all orders of a customer, newest first.
// Never returns nil (JSON gives [] not null).
func (s *Store) ListOrdersByCustomer(ctx context.Context, customerID string) ([]installment.Order, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, customer_id, amount_cents, currency, status, created_at
		 FROM orders WHERE customer_id = $1
		 ORDER BY created_at DESC`, customerID)
	if err != nil {
		return nil, fmt.Errorf("select orders: %w", err)
	}
	defer rows.Close()

	orders := []installment.Order{}
	ids := []string{}
	for rows.Next() {
		var o installment.Order
		if err := rows.Scan(&o.ID, &o.CustomerID, &o.AmountCents, &o.Currency, &o.Status, &o.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		orders = append(orders, o)
		ids = append(ids, o.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read orders: %w", err)
	}
	if len(orders) == 0 {
		return orders, nil
	}

	// one query for all orders, not one per order
	byOrder, err := s.installmentsFor(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		orders[i].Installments = byOrder[orders[i].ID]
	}
	return orders, nil
}

// installmentsFor loads the installments of many orders at once, grouped by order id.
func (s *Store) installmentsFor(ctx context.Context, orderIDs []string) (map[string][]installment.Installment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, order_id, seq, amount_cents, due_date::text, status, paid_at
		 FROM installments
		 WHERE order_id = ANY($1::uuid[])
		 ORDER BY order_id, seq`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("select installments: %w", err)
	}
	defer rows.Close()

	byOrder := make(map[string][]installment.Installment)
	for rows.Next() {
		var in installment.Installment
		if err := rows.Scan(&in.ID, &in.OrderID, &in.Seq, &in.AmountCents, &in.DueDate, &in.Status, &in.PaidAt); err != nil {
			return nil, fmt.Errorf("scan installment: %w", err)
		}
		byOrder[in.OrderID] = append(byOrder[in.OrderID], in)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read installments: %w", err)
	}
	return byOrder, nil
}

// PayInstallment marks one installment as paid.
//
//	no such installment -> installment.ErrNotFound    (HTTP 404)
//	already paid        -> installment.ErrAlreadyPaid (HTTP 409)
//
// When the last installment is paid, the order becomes "completed".
func (s *Store) PayInstallment(ctx context.Context, id string) (installment.Installment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return installment.Installment{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var in installment.Installment

	// one conditional UPDATE: only if not paid yet (this makes it idempotent)
	err = tx.QueryRow(ctx,
		`UPDATE installments
		 SET status = 'paid', paid_at = now()
		 WHERE id = $1 AND status <> 'paid'
		 RETURNING id, order_id, seq, amount_cents, due_date::text, status, paid_at`,
		id,
	).Scan(&in.ID, &in.OrderID, &in.Seq, &in.AmountCents, &in.DueDate, &in.Status, &in.PaidAt)

	// 0 rows: the installment does not exist or is already paid
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if checkErr := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM installments WHERE id = $1)`,
			id,
		).Scan(&exists); checkErr != nil {
			return installment.Installment{}, fmt.Errorf("check installment exists: %w", checkErr)
		}
		if !exists {
			return installment.Installment{}, installment.ErrNotFound
		}
		return installment.Installment{}, installment.ErrAlreadyPaid
	}
	if err != nil {
		return installment.Installment{}, fmt.Errorf("pay installment: %w", err)
	}

	// lock the order row so parallel payments of the same order run one after the other;
	// otherwise both could miss the other one's payment and never complete the order
	if _, err := tx.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR UPDATE`, in.OrderID); err != nil {
		return installment.Installment{}, fmt.Errorf("lock order: %w", err)
	}
	// complete the order when no unpaid installment is left
	if _, err := tx.Exec(ctx,
		`UPDATE orders SET status = 'completed'
		 WHERE id = $1
		   AND NOT EXISTS (SELECT 1 FROM installments WHERE order_id = $1 AND status <> 'paid')`,
		in.OrderID,
	); err != nil {
		return installment.Installment{}, fmt.Errorf("complete order: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return installment.Installment{}, fmt.Errorf("commit: %w", err)
	}
	return in, nil
}

// MarkOverdue sets pending installments with a due date before today to overdue.
// Returns how many rows changed. Due today is not late; paid is never touched.
func (s *Store) MarkOverdue(ctx context.Context, today time.Time) (int64, error) {
	// strictly "<" today: an installment due today is not late yet
	tag, err := s.pool.Exec(ctx,
		`UPDATE installments
		 SET status = 'overdue'
		 WHERE status = 'pending'
		   AND due_date < $1::date`,
		today.Format(installment.DateLayout))
	if err != nil {
		return 0, fmt.Errorf("mark overdue: %w", err)
	}
	// a second run finds nothing: 0
	return tag.RowsAffected(), nil
}
