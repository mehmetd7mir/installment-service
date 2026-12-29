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

// Store keeps a pool of database connections. It is safe to use from many goroutines.
type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping checks that the database answers. /readyz will use it later.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// CreateOrder saves the order and its 4 installments in ONE transaction:
// either everything is saved, or nothing is.
func (s *Store) CreateOrder(ctx context.Context, customerID string, amountCents int64, currency string, today time.Time) (installment.Order, error) {
	plan, err := installment.Plan(amountCents, today)
	if err != nil {
		return installment.Order{}, err
	}

	// BEGIN: open the transaction.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return installment.Order{}, fmt.Errorf("begin: %w", err)
	}
	// ROLLBACK safety net. If we return early because of an error, this undoes everything.
	// After a successful Commit it does nothing, so it is safe to leave it here.
	defer func() { _ = tx.Rollback(ctx) }()

	// EXAMPLE: insert the order. RETURNING gives us the id and time that the database created.
	// $1, $2 ... are the places for values (never glue text into SQL: SQL injection!).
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

	// Insert the 4 installments, one by one, inside the same transaction.
	for i := range plan {
		// The installment must point to its order. We know the order id only now.
		plan[i].OrderID = order.ID

		// $4::date turns the text "2026-12-19" into a real date.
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

	// COMMIT: everything worked, make it permanent.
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
	if errors.Is(err, pgx.ErrNoRows) { // the query worked, but there is no such row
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
// It never returns nil, so the JSON answer is [] and not null.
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
	for rows.Next() { // one loop turn per row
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

	// ONE query for the installments of ALL these orders (not one query per order).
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

	// Pay with ONE conditional UPDATE: "only if it is not paid yet".
	// RETURNING gives back the changed row; Scan puts it into our variable (same order!).
	err = tx.QueryRow(ctx,
		`UPDATE installments
		 SET status = 'paid', paid_at = now()
		 WHERE id = $1 AND status <> 'paid'
		 RETURNING id, order_id, seq, amount_cents, due_date::text, status, paid_at`,
		id,
	).Scan(&in.ID, &in.OrderID, &in.Seq, &in.AmountCents, &in.DueDate, &in.Status, &in.PaidAt)

	// 0 rows changed. Why? Either there is no such installment, or it is already paid.
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if checkErr := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM installments WHERE id = $1)`,
			id,
		).Scan(&exists); checkErr != nil {
			return installment.Installment{}, fmt.Errorf("check installment exists: %w", checkErr)
		}
		if !exists {
			return installment.Installment{}, installment.ErrNotFound // -> 404
		}
		return installment.Installment{}, installment.ErrAlreadyPaid // -> 409
	}
	if err != nil {
		return installment.Installment{}, fmt.Errorf("pay installment: %w", err)
	}

	// Lock the order row first. Why? Imagine two different installments of the same order
	// are paid at the same moment. Each transaction would think "the other one is still
	// unpaid", so nobody would complete the order. With the lock they go one after the
	// other, and the second one sees the first one's payment.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR UPDATE`, in.OrderID); err != nil {
		return installment.Installment{}, fmt.Errorf("lock order: %w", err)
	}
	// If no unpaid installment is left in this order, the order is completed.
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

// MarkOverdue changes every installment that is still "pending" and whose due date
// is before today to "overdue". It returns how many installments were changed.
// An installment that is due TODAY is not late yet. A paid installment is never touched.
func (s *Store) MarkOverdue(ctx context.Context, today time.Time) (int64, error) {
	// Exec runs a command and tells how many rows it changed (we do not need the rows back).
	// "status = 'pending'" makes sure we never touch a paid installment.
	// "due_date < today" means strictly BEFORE today: an installment due today is not late yet.
	tag, err := s.pool.Exec(ctx,
		`UPDATE installments
		 SET status = 'overdue'
		 WHERE status = 'pending'
		   AND due_date < $1::date`,
		today.Format(installment.DateLayout))
	if err != nil {
		return 0, fmt.Errorf("mark overdue: %w", err)
	}
	// Second run: the rows are already "overdue", so the WHERE finds nothing and this is 0.
	return tag.RowsAffected(), nil
}
