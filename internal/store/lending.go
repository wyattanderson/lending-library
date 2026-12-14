package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// LoanLimit is the maximum number of active loans per member.
const LoanLimit = 5

// Lending rejections are distinct from missing rows (sql.ErrNoRows).
var (
	ErrOnLoan           = errors.New("equipment already on loan")
	ErrUnderMaintenance = errors.New("equipment under maintenance")
	ErrMemberSuspended  = errors.New("member suspended")
	ErrLoanLimit        = errors.New("member has five active loans")
	ErrInvalidDueDate   = errors.New("invalid due date")
	ErrAlreadyReturned  = errors.New("loan already returned")
)

// LoanChange pairs the committed loan with its historical due-date snapshot.
type LoanChange struct {
	Loan     Loan
	Activity LendingActivity
}

// CheckOut checks the equipment and member under the same lock as the insert.
func (s *Store) CheckOut(
	ctx context.Context,
	equipmentID, memberID int64,
	dueAt time.Time,
) (LoanChange, error) {
	return s.changeLoan(ctx, "CHECKED_OUT", func(q *Queries, now int64) (Loan, error) {
		state, err := q.checkoutState(
			ctx,
			checkoutStateParams{EquipmentID: equipmentID, MemberID: memberID},
		)
		if err != nil {
			return Loan{}, err
		}
		switch {
		case state.OnLoan > 0:
			return Loan{}, ErrOnLoan
		case state.Condition == "UNDER_MAINTENANCE":
			return Loan{}, ErrUnderMaintenance
		case state.Status == "SUSPENDED":
			return Loan{}, ErrMemberSuspended
		case state.ActiveCount >= LoanLimit:
			return Loan{}, ErrLoanLimit
		case dueAt.UnixMicro() <= now:
			return Loan{}, ErrInvalidDueDate
		}
		return q.insertLoan(ctx, insertLoanParams{
			EquipmentID:  equipmentID,
			MemberID:     memberID,
			CheckedOutAt: now,
			DueAt:        dueAt.UnixMicro(),
		})
	})
}

// ExtendLoan moves an active loan's due date later and into the future.
func (s *Store) ExtendLoan(ctx context.Context, id int64, dueAt time.Time) (LoanChange, error) {
	return s.changeLoan(ctx, "EXTENDED", func(q *Queries, now int64) (Loan, error) {
		loan, err := q.GetLoan(ctx, id)
		if err != nil {
			return Loan{}, err
		}
		if loan.ReturnedAt.Valid {
			return Loan{}, ErrAlreadyReturned
		}
		if dueAt.UnixMicro() <= now || dueAt.UnixMicro() <= loan.DueAt {
			return Loan{}, ErrInvalidDueDate
		}
		return q.extendLoan(ctx, extendLoanParams{ID: id, DueAt: dueAt.UnixMicro()})
	})
}

// ReturnLoan records the return and any condition change before the item can be lent again.
func (s *Store) ReturnLoan(
	ctx context.Context,
	id int64,
	condition sql.NullString,
) (LoanChange, error) {
	return s.changeLoan(ctx, "RETURNED", func(q *Queries, now int64) (Loan, error) {
		loan, err := q.returnLoan(
			ctx,
			returnLoanParams{ID: id, ReturnedAt: sql.NullInt64{Int64: now, Valid: true}},
		)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := q.GetLoan(ctx, id); err != nil {
				return Loan{}, err
			}
			return Loan{}, ErrAlreadyReturned
		}
		if err == nil && condition.Valid {
			_, err = q.UpdateEquipment(
				ctx,
				UpdateEquipmentParams{ID: loan.EquipmentID, Condition: condition},
			)
		}
		return loan, err
	})
}

func (s *Store) changeLoan(
	ctx context.Context,
	kind string,
	change func(*Queries, int64) (Loan, error),
) (LoanChange, error) {
	tx, err := s.pool.BeginTx(ctx, nil)
	if err != nil {
		return LoanChange{}, err
	}
	defer func() { _ = tx.Rollback() }()

	q := s.WithTx(tx)
	now := time.Now().UnixMicro()
	loan, err := change(q, now)
	if err != nil {
		return LoanChange{}, err
	}
	activity, err := q.insertActivity(ctx, insertActivityParams{
		LoanID: loan.ID, Kind: kind, OccurredAt: now, DueAt: loan.DueAt,
	})
	if err != nil {
		return LoanChange{}, err
	}
	if err := tx.Commit(); err != nil {
		return LoanChange{}, err
	}
	return LoanChange{Loan: loan, Activity: activity}, nil
}
