package installment

import (
	"errors"
	"time"
)

// Statuses. They are plain strings because the database stores them as text.
const (
	StatusPending = "pending"
	StatusPaid    = "paid"
	StatusOverdue = "overdue"

	OrderActive    = "active"
	OrderCompleted = "completed"
)

// Errors that the store returns. The HTTP layer turns them into status codes.
var (
	ErrNotFound    = errors.New("not found")                // -> 404
	ErrAlreadyPaid = errors.New("installment already paid") // -> 409
)

// Installment is one part of an order.
// DueDate is a "2006-01-02" string, because the database column is a date (no time, no timezone).
// PaidAt is a pointer: nil means "not paid yet" (it becomes null in JSON).
type Installment struct {
	ID          string     `json:"id"`
	OrderID     string     `json:"order_id"`
	Seq         int        `json:"seq"`
	AmountCents int64      `json:"amount_cents"`
	DueDate     string     `json:"due_date"`
	Status      string     `json:"status"`
	PaidAt      *time.Time `json:"paid_at"`
}

// Order is one purchase that is paid in 4 installments.
type Order struct {
	ID           string        `json:"id"`
	CustomerID   string        `json:"customer_id"`
	AmountCents  int64         `json:"amount_cents"`
	Currency     string        `json:"currency"`
	Status       string        `json:"status"`
	CreatedAt    time.Time     `json:"created_at"`
	Installments []Installment `json:"installments"`
}
