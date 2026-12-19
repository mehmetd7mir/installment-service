package installment

import "time"

const (
	// IntervalDays is the number of days between two installments.
	IntervalDays = 14

	// DateLayout is how Go writes the format YYYY-MM-DD (yes, it uses this exact date as an example).
	DateLayout = "2006-01-02"
)

// Plan builds the 4 installments of a new order.
// The first one is due on start, the next ones every 14 days: +0, +14, +28, +42.
// ID and OrderID stay empty here; the database fills them in later.
func Plan(amountCents int64, start time.Time) ([]Installment, error) {
	parts, err := Split(amountCents)
	if err != nil {
		return nil, err
	}

	plan := make([]Installment, len(parts))
	for i, amount := range parts {
		due := start.AddDate(0, 0, i*IntervalDays)

		plan[i] = Installment{
			Seq:         i + 1,
			AmountCents: amount,
			DueDate:     due.Format(DateLayout),
			Status:      StatusPending,
		}
	}
	return plan, nil
}
