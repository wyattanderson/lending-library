// Package lending defines workshop identities and borrowing rules.
package lending

import "errors"

// LoanLimit is the maximum number of unreturned loans per member, including overdue loans.
const LoanLimit = 5

// Expected lending rejections are distinct from persistence failures.
var (
	ErrEquipmentNotFound = errors.New("equipment not found")
	ErrMemberNotFound    = errors.New("member not found")
	ErrOnLoan            = errors.New("equipment already on loan")
	ErrMaintenance       = errors.New("equipment under maintenance")
	ErrSuspended         = errors.New("member suspended")
	ErrLoanLimit         = errors.New("loan limit reached")
	ErrInvalidDueDate    = errors.New("invalid due time")
	ErrLoanNotFound      = errors.New("loan not found")
	ErrAlreadyReturned   = errors.New("loan already returned")
)

// CheckoutState is read under the same write lock as the new loan.
type CheckoutState struct {
	OnLoan           bool
	UnderMaintenance bool
	Suspended        bool
	ActiveCount      int64
}

// Check compares timestamps at the microsecond precision used to record the loan.
func (s CheckoutState) Check(checkedOutAt, dueAt int64) error {
	switch {
	case s.OnLoan:
		return ErrOnLoan
	case s.UnderMaintenance:
		return ErrMaintenance
	case s.Suspended:
		return ErrSuspended
	case s.ActiveCount >= LoanLimit:
		return ErrLoanLimit
	case dueAt <= checkedOutAt:
		return ErrInvalidDueDate
	}
	return nil
}
