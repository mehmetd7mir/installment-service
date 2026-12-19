// Package store is the only place that talks to Postgres.
package store

import (
	"context"
	"fmt"
	"time"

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
