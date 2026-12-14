package graph

import (
	"context"
	"database/sql"
	"errors"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

func notFound(id string) *model.NotFoundError {
	return &model.NotFoundError{RequestedID: id, Message: "Record not found."}
}

func invalidDueDate() *model.InvalidDueDateError {
	return &model.InvalidDueDateError{
		Message: "Choose a future due date later than the current due date, if any.",
	}
}

func (r *Resolver) loanChanged(ctx context.Context, c store.LoanChange) *model.LoanChange {
	l := loadersFor(ctx)
	change := &model.LoanChange{Loan: l.cacheLoan(c.Loan), Activity: activity(c.Activity)}
	l.activities.Prime(c.Activity.ID, change.Activity)
	r.changes.publish(change)
	return change
}

func (r *Resolver) checkOut(
	ctx context.Context,
	input model.CheckOutEquipmentInput,
) (model.CheckOutEquipmentResult, error) {
	itemID, ok := localID(input.EquipmentID, "equipment")
	if !ok {
		return notFound(input.EquipmentID), nil
	}
	memberID, ok := localID(input.MemberID, "member")
	if !ok {
		return notFound(input.MemberID), nil
	}
	change, err := r.store.CheckOut(ctx, itemID, memberID, input.DueAt)
	l := loadersFor(ctx)
	switch {
	case err == nil:
		return r.loanChanged(ctx, change), nil
	case errors.Is(err, sql.ErrNoRows):
		item, err := optional(l.equipment.Load(ctx, itemID))
		if err != nil {
			return nil, err
		}
		if item == nil {
			return notFound(input.EquipmentID), nil
		}
		return notFound(input.MemberID), nil
	case errors.Is(err, store.ErrOnLoan):
		item, loadErr := l.equipment.Load(ctx, itemID)
		return &model.EquipmentOnLoanError{Message: err.Error(), Equipment: item}, loadErr
	case errors.Is(err, store.ErrUnderMaintenance):
		item, loadErr := l.equipment.Load(ctx, itemID)
		return &model.EquipmentUnderMaintenanceError{Message: err.Error(), Equipment: item}, loadErr
	case errors.Is(err, store.ErrMemberSuspended):
		m, loadErr := l.members.Load(ctx, memberID)
		return &model.MemberSuspendedError{Message: err.Error(), Member: m}, loadErr
	case errors.Is(err, store.ErrLoanLimit):
		m, loadErr := l.members.Load(ctx, memberID)
		return &model.LoanLimitReachedError{
			Message: err.Error(),
			Member:  m,
			Limit:   store.LoanLimit,
		}, loadErr
	case errors.Is(err, store.ErrInvalidDueDate):
		return invalidDueDate(), nil
	default:
		return nil, err
	}
}

func (r *Resolver) updateEquipment(
	ctx context.Context,
	input model.UpdateEquipmentInput,
) (model.UpdateEquipmentResult, error) {
	id, ok := localID(input.EquipmentID, "equipment")
	if !ok {
		return notFound(input.EquipmentID), nil
	}
	args := store.UpdateEquipmentParams{ID: id}
	if input.Name != nil {
		args.Name = sql.NullString{String: *input.Name, Valid: true}
	}
	if input.Condition != nil {
		args.Condition = sql.NullString{String: string(*input.Condition), Valid: true}
	}
	l := loadersFor(ctx)
	if input.CategoryID != nil {
		categoryID, ok := localID(*input.CategoryID, "category")
		if !ok {
			return notFound(*input.CategoryID), nil
		}
		c, err := optional(l.categories.Load(ctx, categoryID))
		if err != nil {
			return nil, err
		}
		if c == nil {
			return notFound(*input.CategoryID), nil
		}
		args.CategoryID = sql.NullInt64{Int64: categoryID, Valid: true}
	}
	row, err := r.store.UpdateEquipment(ctx, args)
	if errors.Is(err, sql.ErrNoRows) {
		// The conditional UPDATE also skips an item that is currently on loan.
		item, err := optional(l.equipment.Load(ctx, id))
		if err != nil {
			return nil, err
		}
		if item == nil {
			return notFound(input.EquipmentID), nil
		}
		return &model.EquipmentOnLoanError{Message: store.ErrOnLoan.Error(), Equipment: item}, nil
	}
	if err != nil {
		return nil, err
	}
	change := &model.EquipmentChange{Equipment: equipment(row)}
	l.equipment.Prime(id, change.Equipment)
	r.changes.publish(change)
	return change, nil
}
