package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// newTestStore connects to a real Postgres. The tests are skipped when
// TEST_DATABASE_URL is not set, so "go test ./..." still works without a database.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set, skipping integration test")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return New(pool)
}

func TestCreateOrder(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	// A new customer id for every run, so old test data does not disturb us.
	customer := fmt.Sprintf("test-%d", time.Now().UnixNano())
	today := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)

	order, err := s.CreateOrder(ctx, customer, 1001, "USD", today)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if order.ID == "" || len(order.Installments) != 4 {
		t.Fatalf("got id %q and %d installments, want an id and 4 installments", order.ID, len(order.Installments))
	}

	// Look at the database itself, not only at what the function returned.
	var count int
	var sum int64
	err = s.pool.QueryRow(ctx,
		`SELECT count(*), sum(amount_cents) FROM installments WHERE order_id = $1`, order.ID,
	).Scan(&count, &sum)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if count != 4 || sum != 1001 {
		t.Errorf("database has %d installments adding up to %d, want 4 and 1001", count, sum)
	}
}

// Too small amount: the error must come BEFORE anything is saved.
func TestCreateOrderTooSmallSavesNothing(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	customer := fmt.Sprintf("test-%d", time.Now().UnixNano())

	if _, err := s.CreateOrder(ctx, customer, 3, "USD", time.Now()); err == nil {
		t.Fatal("expected an error for amount 3")
	}

	var count int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE customer_id = $1`, customer).Scan(&count); err != nil {
		t.Fatalf("select: %v", err)
	}
	if count != 0 {
		t.Errorf("database has %d orders, want 0", count)
	}
}
