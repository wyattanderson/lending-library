package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/lending"
)

// LoanWriter records a loan change and its activity in one SQLite transaction.
type LoanWriter struct{ db *sql.DB }

// NewLoanWriter uses the immediate transactions configured by Open.
func NewLoanWriter(db *sql.DB) *LoanWriter { return &LoanWriter{db: db} }

// LoanChange contains the two committed records.
type LoanChange struct {
	Loan     Loan
	Activity LendingActivity
}

func (w *LoanWriter) change(
	ctx context.Context, kind string, apply func(*Queries, int64) (Loan, error),
) (LoanChange, error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return LoanChange{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// A competing writer may have held the lock past the requested due time.
	now := time.Now().UnixMicro()
	q := New(tx)
	loan, err := apply(q, now)
	if err != nil {
		return LoanChange{}, err
	}
	event, err := q.insertActivity(ctx, insertActivityParams{
		ID:         identity.LendingActivityID(ulid.Make()),
		LoanID:     loan.ID,
		Kind:       kind,
		OccurredAt: now,
		DueAt:      loan.DueAt,
	})
	if err != nil {
		return LoanChange{}, err
	}
	if err := tx.Commit(); err != nil {
		return LoanChange{}, err
	}
	return LoanChange{Loan: loan, Activity: event}, nil
}

// CheckoutRejection carries the records that failed the eligibility check.
// Callers can report the conflict without reading those rows again.
type CheckoutRejection struct {
	Equipment Equipment
	Member    Member
	Reason    error
}

func (e *CheckoutRejection) Error() string { return e.Reason.Error() }
func (e *CheckoutRejection) Unwrap() error { return e.Reason }

// CheckOut checks the item and borrower before creating an active loan.
func (w *LoanWriter) CheckOut(
	ctx context.Context, item identity.EquipmentID, member identity.MemberID, dueAt time.Time,
) (LoanChange, error) {
	return w.change(ctx, "CHECKED_OUT", func(q *Queries, now int64) (Loan, error) {
		state, err := q.checkoutState(ctx, checkoutStateParams{EquipmentID: item, MemberID: member})
		if errors.Is(err, sql.ErrNoRows) {
			// The joined eligibility query needs both rows. Resolve which ID was
			// absent only on this path, while still holding the lock.
			_, err = q.GetEquipment(ctx, item)
			if errors.Is(err, sql.ErrNoRows) {
				return Loan{}, lending.ErrEquipmentNotFound
			}
			if err == nil {
				return Loan{}, lending.ErrMemberNotFound
			}
		}
		if err != nil {
			return Loan{}, err
		}
		eligibility := lending.CheckoutState{
			OnLoan:           state.OnLoan != 0,
			UnderMaintenance: state.Equipment.Condition == "UNDER_MAINTENANCE",
			Suspended:        state.Member.Status == "SUSPENDED",
			ActiveCount:      state.ActiveCount,
		}
		if err := eligibility.Check(now, dueAt.UnixMicro()); err != nil {
			return Loan{}, &CheckoutRejection{
				Equipment: state.Equipment,
				Member:    state.Member,
				Reason:    err,
			}
		}
		return q.insertLoan(ctx, insertLoanParams{
			ID:           identity.LoanID(ulid.Make()),
			EquipmentID:  item,
			MemberID:     member,
			CheckedOutAt: now,
			DueAt:        dueAt.UnixMicro(),
		})
	})
}

// AlreadyReturnedError carries the loan as seen under the write lock.
type AlreadyReturnedError struct{ Loan Loan }

func (e *AlreadyReturnedError) Error() string { return lending.ErrAlreadyReturned.Error() }
func (e *AlreadyReturnedError) Unwrap() error { return lending.ErrAlreadyReturned }

// A guarded return or extension missed. Only an extension can fail on
// an active loan, when its new due time is too early.
func (q *Queries) loanConflict(ctx context.Context, id identity.LoanID) error {
	loan, err := q.GetLoan(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return lending.ErrLoanNotFound
	case err != nil:
		return err
	case loan.ReturnedAt.Valid:
		return &AlreadyReturnedError{Loan: loan}
	default:
		return lending.ErrInvalidDueDate
	}
}

// Extend moves an active loan's due time forward, including overdue loans.
func (w *LoanWriter) Extend(
	ctx context.Context, id identity.LoanID, dueAt time.Time,
) (LoanChange, error) {
	return w.change(ctx, "EXTENDED", func(q *Queries, now int64) (Loan, error) {
		due := dueAt.UnixMicro()
		if due <= now {
			return Loan{}, q.loanConflict(ctx, id)
		}
		loan, err := q.extendLoan(ctx, extendLoanParams{ID: id, DueAt: due})
		if errors.Is(err, sql.ErrNoRows) {
			return Loan{}, q.loanConflict(ctx, id)
		}
		return loan, err
	})
}

// Return closes an active loan before optionally changing the item's condition.
func (w *LoanWriter) Return(
	ctx context.Context, id identity.LoanID, condition *string,
) (LoanChange, error) {
	return w.change(ctx, "RETURNED", func(q *Queries, now int64) (Loan, error) {
		loan, err := q.returnLoan(ctx, returnLoanParams{
			ID: id, ReturnedAt: sql.NullInt64{Int64: now, Valid: true},
		})
		if errors.Is(err, sql.ErrNoRows) {
			return Loan{}, q.loanConflict(ctx, id)
		}
		if err != nil {
			return Loan{}, err
		}
		if condition != nil {
			_, err = q.UpdateEquipment(ctx, UpdateEquipmentParams{
				ID: loan.EquipmentID, Condition: sql.NullString{String: *condition, Valid: true},
			})
			if err != nil {
				return Loan{}, err
			}
		}
		return loan, nil
	})
}
