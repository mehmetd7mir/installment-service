package installment

import "errors"

// NumInstallments is how many parts an order is split into.
const NumInstallments = 4

// ErrAmountTooSmall: below 4 cents an installment would get less than 1 cent.
var ErrAmountTooSmall = errors.New("amount must be at least 4 cents")

// Split divides the amount into 4 installments. Money is integer cents, never float.
// The remainder goes to the first one: 1001 -> [251 250 250 250].
func Split(amountCents int64) ([]int64, error) {
	if amountCents < NumInstallments {
		return nil, ErrAmountTooSmall
	}

	base := amountCents / NumInstallments
	rest := amountCents % NumInstallments

	parts := make([]int64, NumInstallments)
	for i := range parts {
		parts[i] = base
	}
	parts[0] += rest

	return parts, nil
}
