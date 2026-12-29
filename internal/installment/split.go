package installment

import "errors"

// NumInstallments is how many parts an order is split into.
const NumInstallments = 4

// ErrAmountTooSmall means the amount is below 4 cents,
// so each installment cannot get at least 1 cent.
var ErrAmountTooSmall = errors.New("amount must be at least 4 cents")

// Split divides amountCents into 4 installments.
// Money is ALWAYS an integer number of cents (never float).
// The remainder goes to the first installment. Example: 1001 -> [251 250 250 250]
// If the amount is smaller than 4 (including 0 and negative), it returns ErrAmountTooSmall.
func Split(amountCents int64) ([]int64, error) {
	if amountCents < NumInstallments {
		return nil, ErrAmountTooSmall
	}

	base := amountCents / NumInstallments // the share of one installment
	rest := amountCents % NumInstallments // what is left over

	parts := make([]int64, NumInstallments)
	for i := range parts {
		parts[i] = base
	}
	parts[0] += rest

	return parts, nil
}
