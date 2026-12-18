package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/loader"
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
	itemID, err := identity.As[identity.EquipmentKind](input.EquipmentID)
	if err != nil {
		return notFound(input.EquipmentID, "Equipment not found."), nil
	}
	memberID, err := identity.As[identity.MemberKind](input.MemberID)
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
	loanID, err := identity.As[identity.LoanKind](id)
	if err != nil {
		return notFound(id, "Loan not found."), nil
	}
	var next *string
	if condition != nil {
		value := condition.String()
		next = &value
	}
	change, err := r.loans.Return(ctx, loanID, next)
	if errors.Is(err, lending.ErrNoActiveLoan) {
		loan, err := loanByID(ctx, r.db).Load(ctx, loanID)
		if errors.Is(err, loader.ErrNotFound) {
			return notFound(id, "Loan not found."), nil
		}
		if err != nil {
			return nil, err
		}
		return &model.LoanAlreadyReturnedError{
			Loan:    loan,
			Message: "This loan was already returned.",
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return loanChange(change), nil
}
