package graph

import (
	"context"
	"errors"

	"github.com/wyattanderson/lending-library/internal/graph/batch"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

func equipmentKey(item *model.Equipment) identity.EquipmentID { return item.DBID }

var currentLoanByEquipment = loader.NewIndexed(
	(*store.Queries).CurrentLoansByEquipmentIDs,
	func(row store.Loan) (identity.EquipmentID, *model.Loan) {
		return row.EquipmentID, loanFromRow(row)
	},
)

var currentLoan = batch.By(currentLoanByEquipment, equipmentKey).
	When(func(_ context.Context, item *model.Equipment) (bool, error) {
		return item.Condition == model.EquipmentConditionServiceable, nil
	})

func (r equipmentResolver) CurrentLoan(
	ctx context.Context,
	item *model.Equipment,
) (*model.Loan, error) {
	loan, err := currentLoan.Load(ctx, r.db, item)
	if errors.Is(err, loader.ErrNotFound) {
		return nil, nil
	}
	if loan != nil {
		loanByID(ctx, r.db).Prime(loan.DBID, loan)
	}
	return loan, err
}

func (r equipmentResolver) Availability(
	ctx context.Context, item *model.Equipment,
) (model.EquipmentAvailability, error) {
	loan, err := r.CurrentLoan(ctx, item)
	if err != nil {
		return "", err
	}
	if item.Condition == model.EquipmentConditionUnderMaintenance {
		return model.EquipmentAvailabilityUnderMaintenance, nil
	}
	if loan != nil {
		return model.EquipmentAvailabilityOnLoan, nil
	}
	return model.EquipmentAvailabilityAvailable, nil
}

func (p loanPage) historyByEquipment(
	ctx context.Context, ids []identity.EquipmentID,
) ([]store.Loan, error) {
	params := store.HistoryByEquipmentIDsParams{Ids: ids, PageSize: p.limit}
	if p.hasAfter {
		params.SetAfter(p.after)
	}
	return p.db.HistoryByEquipmentIDs(ctx, params)
}

var historyByEquipment = loader.NewGrouped(
	loanPage.historyByEquipment,
	func(row store.Loan) identity.EquipmentID { return row.EquipmentID },
)

var loanCountByEquipment = loader.NewIndexed(
	(*store.Queries).LoanCountsByEquipmentIDs,
	func(row store.LoanCountsByEquipmentIDsRow) (identity.EquipmentID, int64) {
		return row.EquipmentID, row.Total
	},
)

var (
	equipmentHistoryPages = batch.Connection(historyByEquipment, equipmentKey, loanPage.edges)
	equipmentLoanCount    = batch.Value(loanCountByEquipment, equipmentKey)
)

func (r equipmentResolver) LoanHistory(
	ctx context.Context, item *model.Equipment, first int32, after *store.ListLoansCursor,
) (*model.LoanConnection, error) {
	return loanConnection(ctx, r.db, item, first, after, equipmentHistoryPages, equipmentLoanCount)
}
