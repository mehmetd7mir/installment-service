package installment

import (
	"slices"
	"testing"
)

// Table-driven test: each row is one scenario, the loop below runs all of them.
func TestSplit(t *testing.T) {
	tests := []struct {
		name    string
		amount  int64
		want    []int64
		wantErr bool
	}{
		{name: "divides evenly", amount: 1000, want: []int64{250, 250, 250, 250}},
		{name: "remainder 1", amount: 1001, want: []int64{251, 250, 250, 250}},
		{name: "remainder 3", amount: 1003, want: []int64{253, 250, 250, 250}},
		{name: "smallest valid amount", amount: 4, want: []int64{1, 1, 1, 1}},
		{name: "too small", amount: 3, wantErr: true},
		{name: "zero", amount: 0, wantErr: true},
		{name: "negative", amount: -100, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Split(tc.amount)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Split(%d) error = %v, want error = %v", tc.amount, err, tc.wantErr)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("Split(%d) = %v, want %v", tc.amount, got, tc.want)
			}
			// Rule that must always be true: the installments add up to the original amount.
			var sum int64
			for _, v := range got {
				sum += v
			}
			if err == nil && sum != tc.amount {
				t.Errorf("sum is %d, want %d", sum, tc.amount)
			}
		})
	}
}
