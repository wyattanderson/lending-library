package graph

import (
	"context"
	"errors"
	"time"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

type activityResolver struct{ *resolverRoot }

func (r *resolverRoot) LendingActivity() LendingActivityResolver { return activityResolver{r} }

func activityFromRow(row store.LendingActivity) *model.LendingActivity {
	return &model.LendingActivity{
		Record:     relay.NewRecord(row.ID),
		LoanID:     row.LoanID,
		Kind:       model.LendingActivityKind(row.Kind),
		OccurredAt: time.UnixMicro(row.OccurredAt).UTC(),
		DueAt:      time.UnixMicro(row.DueAt).UTC(),
	}
}

var activityByID = loader.NewIndexed(
	(*store.Queries).ActivitiesByIDs,
	func(row store.LendingActivity) (lending.ActivityID, *model.LendingActivity) {
		return row.ID, activityFromRow(row)
	},
)

var activityLoan = batch.By(loanByID, func(event *model.LendingActivity) lending.LoanID {
	return event.LoanID
})

func (r activityResolver) Loan(
	ctx context.Context,
	event *model.LendingActivity,
) (*model.Loan, error) {
	return activityLoan.Load(ctx, r.db, event)
}

func (r overviewResolver) RecentActivity(
	ctx context.Context,
	_ *model.WorkshopOverview,
	limit int32,
) ([]*model.LendingActivity, error) {
	if limit < 0 {
		return nil, errors.New("limit must be non-negative")
	}
	if limit == 0 {
		return []*model.LendingActivity{}, nil
	}
	rows, err := r.db.RecentActivity(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	events := make([]*model.LendingActivity, len(rows))
	byID := activityByID(ctx, r.db)
	for i, row := range rows {
		events[i] = activityFromRow(row)
		byID.Prime(row.ID, events[i])
	}
	return events, nil
}
