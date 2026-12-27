package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

func loanChange(change store.LoanChange) *model.LoanChange {
	return &model.LoanChange{
		Loan:     loanFromRow(change.Loan),
		Activity: activityFromRow(change.Activity),
	}
}

func notFound(id identity.NodeID, message string) *model.NotFoundError {
	return &model.NotFoundError{RequestedID: id, Message: message}
}

func (r mutationResolver) CheckOutEquipment(
	ctx context.Context, input model.CheckOutEquipmentInput,
) (model.CheckOutEquipmentResult, error) {
	itemID, err := identity.As[lending.EquipmentKind](input.EquipmentID)
	if err != nil {
		return notFound(input.EquipmentID, "Equipment not found."), nil
	}
	memberID, err := identity.As[lending.MemberKind](input.MemberID)
	if err != nil {
		return notFound(input.MemberID, "Member not found."), nil
	}

	change, err := r.loans.CheckOut(ctx, itemID, memberID, input.DueAt)
	switch {
	case err == nil:
		return loanChange(change), nil
	case errors.Is(err, lending.ErrEquipmentNotFound):
		return notFound(input.EquipmentID, "Equipment not found."), nil
	case errors.Is(err, lending.ErrMemberNotFound):
		return notFound(input.MemberID, "Member not found."), nil
	}
	rejected, ok := errors.AsType[*store.CheckoutRejection](err)
	if !ok {
		return nil, err
	}
	switch rejected.Reason {
	case lending.ErrInvalidDueDate:
		return &model.InvalidDueDateError{Message: "Choose a future due date."}, nil
	case lending.ErrOnLoan:
		return &model.EquipmentOnLoanError{
			Equipment: equipmentFromRow(rejected.Equipment),
			Message:   "This item is already on loan.",
		}, nil
	case lending.ErrMaintenance:
		return &model.EquipmentUnderMaintenanceError{
			Equipment: equipmentFromRow(rejected.Equipment),
			Message:   "This item is under maintenance.",
		}, nil
	case lending.ErrSuspended:
		return &model.MemberSuspendedError{
			Member:  memberFromRow(rejected.Member),
			Message: "This member is suspended. Choose another member.",
		}, nil
	case lending.ErrLoanLimit:
		return &model.LoanLimitReachedError{
			Member:  memberFromRow(rejected.Member),
			Limit:   lending.LoanLimit,
			Message: fmt.Sprintf("This member already has %d active loans.", lending.LoanLimit),
		}, nil
	default:
		return nil, err
	}
}

func (r mutationResolver) ReturnLoan(
	ctx context.Context, id identity.NodeID, condition *model.EquipmentCondition,
) (model.ReturnLoanResult, error) {
	loanID, err := identity.As[lending.LoanKind](id)
	if err != nil {
		return notFound(id, "Loan not found."), nil
	}
	var next *string
	if condition != nil {
		value := condition.String()
		next = &value
	}
	change, err := r.loans.Return(ctx, loanID, next)
	return loanWriteResult(id, change, err)
}

func (r mutationResolver) ExtendLoan(
	ctx context.Context, input model.ExtendLoanInput,
) (model.ExtendLoanResult, error) {
	loanID, err := identity.As[lending.LoanKind](input.LoanID)
	if err != nil {
		return notFound(input.LoanID, "Loan not found."), nil
	}
	change, err := r.loans.Extend(ctx, loanID, input.DueAt)
	if errors.Is(err, lending.ErrInvalidDueDate) {
		return &model.InvalidDueDateError{
			Message: "Choose a future date later than the current due date.",
		}, nil
	}
	return loanWriteResult(input.LoanID, change, err)
}

type existingLoanResult interface {
	model.ReturnLoanResult
	model.ExtendLoanResult
}

func loanWriteResult(
	id identity.NodeID,
	change store.LoanChange,
	err error,
) (existingLoanResult, error) {
	if err == nil {
		return loanChange(change), nil
	}
	if returned, ok := errors.AsType[*store.AlreadyReturnedError](err); ok {
		return &model.LoanAlreadyReturnedError{
			Loan:    loanFromRow(returned.Loan),
			Message: "This loan was already returned.",
		}, nil
	}
	if errors.Is(err, lending.ErrLoanNotFound) {
		return notFound(id, "Loan not found."), nil
	}
	return nil, err
}
