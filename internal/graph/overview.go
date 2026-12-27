package graph

import (
	"context"
	"slices"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

type overviewResolver struct{ *resolverRoot }

func (r *resolverRoot) WorkshopOverview() WorkshopOverviewResolver { return overviewResolver{r} }

type overviewID = identity.ID[lending.WorkshopOverviewKind]

// An activity-only selection can resolve the singleton without reading counts.
// Keep that projection separate so an alias requesting counts always sees them.
type overviewSource struct {
	db     *store.Queries
	counts bool
}

func overviewByID(
	ctx context.Context,
	db *store.Queries,
) *loader.Loader[overviewID, *model.WorkshopOverview] {
	return overviews(ctx, overviewSource{
		db: db,
		counts: graphql.AnyFieldRequested(ctx,
			"equipmentCount", "availableEquipmentCount", "equipmentUnderMaintenanceCount",
			"memberCount", "loanCount", "activeLoanCount", "overdueLoanCount",
		),
	})
}

var overviews = loader.New(
	func(ctx context.Context, source overviewSource, ids []overviewID) (map[overviewID]*model.WorkshopOverview, error) {
		var id overviewID
		if !slices.Contains(ids, id) {
			return nil, nil
		}
		overview := &model.WorkshopOverview{
			ID: identity.SingletonID[lending.WorkshopOverviewKind](),
		}
		if source.counts {
			row, err := source.db.GetOverview(ctx, loanAsOf(ctx))
			if err != nil {
				return nil, err
			}
			if err := populateCounts(overview, row); err != nil {
				return nil, err
			}
		}
		return map[overviewID]*model.WorkshopOverview{id: overview}, nil
	},
)

func populateCounts(overview *model.WorkshopOverview, row store.GetOverviewRow) error {
	for _, count := range []struct {
		dest  *int32
		value int64
	}{
		{&overview.EquipmentCount, row.EquipmentCount},
		{&overview.AvailableEquipmentCount, row.AvailableEquipmentCount},
		{&overview.EquipmentUnderMaintenanceCount, row.EquipmentUnderMaintenanceCount},
		{&overview.MemberCount, row.MemberCount},
		{&overview.LoanCount, row.LoanCount},
		{&overview.ActiveLoanCount, row.ActiveLoanCount},
		{&overview.OverdueLoanCount, row.OverdueLoanCount},
	} {
		value, err := graphql.UnmarshalInt32(count.value)
		if err != nil {
			return err
		}
		*count.dest = value
	}
	return nil
}

func (r queryResolver) Overview(ctx context.Context) (*model.WorkshopOverview, error) {
	return overviewByID(ctx, r.db).Load(ctx, overviewID{})
}

type loanChangeResolver struct{ *resolverRoot }

func (r *resolverRoot) LoanChange() LoanChangeResolver { return loanChangeResolver{r} }

func (r loanChangeResolver) Overview(
	ctx context.Context,
	_ *model.LoanChange,
) (*model.WorkshopOverview, error) {
	return overviewByID(ctx, r.db).Load(ctx, overviewID{})
}

type equipmentChangeResolver struct{ *resolverRoot }

func (r *resolverRoot) EquipmentChange() EquipmentChangeResolver { return equipmentChangeResolver{r} }

func (r equipmentChangeResolver) Overview(
	ctx context.Context,
	_ *model.EquipmentChange,
) (*model.WorkshopOverview, error) {
	return overviewByID(ctx, r.db).Load(ctx, overviewID{})
}
