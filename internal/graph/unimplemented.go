package graph

import (
	"context"
	"fmt"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
)

// TODO: Replace these stubs with each feature's resolvers as it comes online.
func unimplemented(ctx context.Context) error {
	field := graphql.GetFieldContext(ctx)
	return fmt.Errorf("%s.%s is not implemented", field.Object, field.Field.Name)
}

func (queryResolver) Overview(ctx context.Context) (*model.WorkshopOverview, error) {
	return nil, unimplemented(ctx)
}

func (queryResolver) Equipment(
	ctx context.Context,
	_ *string,
	_ *identity.NodeID,
	_ *model.EquipmentAvailability,
	_ int32,
	_ *store.ListEquipmentCursor,
) (*model.EquipmentConnection, error) {
	return nil, unimplemented(ctx)
}

func (queryResolver) EquipmentItem(
	ctx context.Context,
	_ identity.NodeID,
) (*model.Equipment, error) {
	return nil, unimplemented(ctx)
}

func (equipmentResolver) Availability(
	ctx context.Context,
	_ *model.Equipment,
) (model.EquipmentAvailability, error) {
	return "", unimplemented(ctx)
}

func (equipmentResolver) CurrentLoan(ctx context.Context, _ *model.Equipment) (*model.Loan, error) {
	return nil, unimplemented(ctx)
}

func (equipmentResolver) LoanHistory(
	ctx context.Context,
	_ *model.Equipment,
	_ int32,
	_ *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	return nil, unimplemented(ctx)
}

func (queryResolver) Loans(
	ctx context.Context,
	_ model.LoanFilter,
	_ int32,
	_ *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	return nil, unimplemented(ctx)
}

func (queryResolver) Loan(ctx context.Context, _ identity.NodeID) (*model.Loan, error) {
	return nil, unimplemented(ctx)
}

type mutationResolver struct{}

func (resolverRoot) Mutation() MutationResolver { return mutationResolver{} }

func (mutationResolver) CheckOutEquipment(
	ctx context.Context,
	_ model.CheckOutEquipmentInput,
) (model.CheckOutEquipmentResult, error) {
	return nil, unimplemented(ctx)
}

func (mutationResolver) ReturnLoan(
	ctx context.Context,
	_ identity.NodeID,
	_ *model.EquipmentCondition,
) (model.ReturnLoanResult, error) {
	return nil, unimplemented(ctx)
}

func (mutationResolver) ExtendLoan(
	ctx context.Context,
	_ model.ExtendLoanInput,
) (model.ExtendLoanResult, error) {
	return nil, unimplemented(ctx)
}

func (mutationResolver) UpdateEquipment(
	ctx context.Context,
	_ model.UpdateEquipmentInput,
) (model.UpdateEquipmentResult, error) {
	return nil, unimplemented(ctx)
}

func (mutationResolver) SetMemberStatus(
	ctx context.Context,
	_ identity.NodeID,
	_ model.MemberStatus,
) (model.SetMemberStatusResult, error) {
	return nil, unimplemented(ctx)
}
