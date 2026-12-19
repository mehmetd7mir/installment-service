package installment

import (
	"errors"
	"testing"
	"time"
)

func TestPlan(t *testing.T) {
	start := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)

	plan, err := Plan(1001, start)
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	wantAmounts := []int64{251, 250, 250, 250}
	// 19 Dec + 14 days = 2 Jan. The year changes in the middle (a good edge case).
	wantDates := []string{"2026-12-19", "2027-01-02", "2027-01-16", "2027-01-30"}

	if len(plan) != 4 {
		t.Fatalf("got %d installments, want 4", len(plan))
	}
	for i, inst := range plan {
		if inst.Seq != i+1 {
			t.Errorf("installment %d: seq = %d, want %d", i, inst.Seq, i+1)
		}
		if inst.AmountCents != wantAmounts[i] {
			t.Errorf("installment %d: amount = %d, want %d", i, inst.AmountCents, wantAmounts[i])
		}
		if inst.DueDate != wantDates[i] {
			t.Errorf("installment %d: due date = %q, want %q", i, inst.DueDate, wantDates[i])
		}
		if inst.Status != StatusPending {
			t.Errorf("installment %d: status = %q, want %q", i, inst.Status, StatusPending)
		}
	}
}

func TestPlanTooSmall(t *testing.T) {
	_, err := Plan(3, time.Now())
	if !errors.Is(err, ErrAmountTooSmall) {
		t.Fatalf("error = %v, want ErrAmountTooSmall", err)
	}
}
