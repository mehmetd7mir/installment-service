package installment

import (
	"errors"
	"time"
)

// statuses are plain strings, stored as text
const (
	StatusPending = "pending"
	StatusPaid    = "paid"
	StatusOverdue = "overdue"

	OrderActive    = "active"
	OrderCompleted = "completed"
)

// returned by the store, mapped to 404 / 409 in the handlers
var (
	ErrNotFound    = errors.New("not found")
	ErrAlreadyPaid = errors.New("installment already paid")
)

// Installment is one part of an order.
// DueDate is YYYY-MM-DD text (the column is a date).
// PaidAt is nil until paid (null in JSON).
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
