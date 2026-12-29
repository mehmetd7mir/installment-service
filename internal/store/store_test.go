package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mehmetd7mir/installment-service/internal/installment"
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

const unknownID = "00000000-0000-0000-0000-000000000000"

func newTestOrder(t *testing.T, s *Store) installment.Order {
	t.Helper()
	customer := fmt.Sprintf("test-%d", time.Now().UnixNano())
	order, err := s.CreateOrder(context.Background(), customer, 1001, "USD", time.Now())
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	return order
}

func TestPayInstallment(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	order := newTestOrder(t, s)
	first := order.Installments[0].ID

	// 1) First payment works.
	paid, err := s.PayInstallment(ctx, first)
	if err != nil {
		t.Fatalf("first payment: %v", err)
	}
	if paid.Status != "paid" || paid.PaidAt == nil {
		t.Errorf("got status %q and paid_at %v, want paid and a time", paid.Status, paid.PaidAt)
	}

	// 2) Paying again is refused (this becomes HTTP 409).
	if _, err := s.PayInstallment(ctx, first); !errors.Is(err, installment.ErrAlreadyPaid) {
		t.Errorf("second payment: error = %v, want ErrAlreadyPaid", err)
	}

	// 3) An id that does not exist (this becomes HTTP 404).
	if _, err := s.PayInstallment(ctx, unknownID); !errors.Is(err, installment.ErrNotFound) {
		t.Errorf("unknown id: error = %v, want ErrNotFound", err)
	}

	// 4) The order is still active, because 3 installments are unpaid.
	got, err := s.GetOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if got.Status != installment.OrderActive {
		t.Errorf("order status = %q, want active", got.Status)
	}
}

// All 4 installments paid at the same moment: the order must still become completed.
func TestPayAllInstallmentsAtOnceCompletesOrder(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	order := newTestOrder(t, s)

	var wg sync.WaitGroup
	for _, in := range order.Installments {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.PayInstallment(ctx, in.ID); err != nil {
				t.Errorf("pay %d: %v", in.Seq, err)
			}
		}()
	}
	wg.Wait()

	got, err := s.GetOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if got.Status != installment.OrderCompleted {
		t.Errorf("order status = %q, want completed", got.Status)
	}
}

// 10 requests pay the SAME installment at the same moment: exactly one may win.
func TestPaySameInstallmentTwiceAtOnce(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := newTestOrder(t, s).Installments[0].ID

	var wg sync.WaitGroup
	var ok, conflict atomic.Int32
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.PayInstallment(ctx, id)
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, installment.ErrAlreadyPaid):
				conflict.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()

	if ok.Load() != 1 || conflict.Load() != 9 {
		t.Errorf("got %d successes and %d conflicts, want 1 and 9", ok.Load(), conflict.Load())
	}
}

func TestListOrdersByCustomer(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	order := newTestOrder(t, s)

	orders, err := s.ListOrdersByCustomer(ctx, order.CustomerID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(orders) != 1 || len(orders[0].Installments) != 4 {
		t.Errorf("got %d orders, want 1 order with 4 installments", len(orders))
	}

	// A customer without orders gets an empty list, not an error and not nil.
	none, err := s.ListOrdersByCustomer(ctx, "nobody-"+order.CustomerID)
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("unknown customer: got %v, %v; want an empty list and no error", none, err)
	}
}

func TestMarkOverdue(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	customer := fmt.Sprintf("test-%d", time.Now().UnixNano())

	// An order that started 40 days ago: the installments are due 40, 26 and 12 days ago,
	// and the last one in 2 days. So three are late and one is not.
	start := time.Now().AddDate(0, 0, -40)
	order, err := s.CreateOrder(ctx, customer, 1001, "USD", start)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	// The customer paid installment 2 in time: it must stay "paid".
	if _, err := s.PayInstallment(ctx, order.Installments[1].ID); err != nil {
		t.Fatalf("pay: %v", err)
	}

	changed, err := s.MarkOverdue(ctx, time.Now())
	if err != nil {
		t.Fatalf("MarkOverdue: %v", err)
	}
	if changed < 2 { // other test data in the database can add more, so "at least"
		t.Errorf("changed = %d, want at least 2", changed)
	}

	got, err := s.GetOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	want := []string{"overdue", "paid", "overdue", "pending"}
	for i, in := range got.Installments {
		if in.Status != want[i] {
			t.Errorf("installment %d: status = %q, want %q", in.Seq, in.Status, want[i])
		}
	}

	// Running it a second time changes nothing (safe to run every 5 minutes).
	again, err := s.MarkOverdue(ctx, time.Now())
	if err != nil {
		t.Fatalf("MarkOverdue again: %v", err)
	}
	if again != 0 {
		t.Errorf("second run changed %d rows, want 0", again)
	}
}
