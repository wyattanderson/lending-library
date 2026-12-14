package graph

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

// Resolver holds dependencies shared by the GraphQL resolvers.
type Resolver struct {
	store   *store.Store
	changes changes
}

const workshopID = "workshop"

func globalID(kind string, id int64) string {
	return kind + "-" + strconv.FormatInt(id, 10)
}

func localID(id, kind string) (int64, bool) {
	prefix, value, ok := strings.Cut(id, "-")
	n, err := strconv.ParseInt(value, 10, 64)
	return n, ok && prefix == kind && err == nil && strconv.FormatInt(n, 10) == value
}

func category(c store.Category) *model.Category {
	return &model.Category{ID: globalID("category", c.ID), Name: c.Name}
}

func equipment(e store.Equipment) *model.Equipment {
	return &model.Equipment{
		ID:         globalID("equipment", e.ID),
		LocalID:    e.ID,
		AssetTag:   e.AssetTag,
		Name:       e.Name,
		CategoryID: e.CategoryID,
		Condition:  model.EquipmentCondition(e.Condition),
	}
}

func member(m store.Member) *model.Member {
	return &model.Member{
		ID:      globalID("member", m.ID),
		LocalID: m.ID,
		Name:    m.Name,
		Status:  model.MemberStatus(m.Status),
	}
}

func instant(us int64) time.Time { return time.UnixMicro(us).UTC() }

func loan(l store.Loan, asOf int64) *model.Loan {
	result := &model.Loan{
		ID:           globalID("loan", l.ID),
		EquipmentID:  l.EquipmentID,
		MemberID:     l.MemberID,
		CheckedOutAt: instant(l.CheckedOutAt),
		DueAt:        instant(l.DueAt),
		Status:       model.LoanStatusActive,
	}
	if l.ReturnedAt.Valid {
		result.Status = model.LoanStatusReturned
		result.ReturnedAt = new(instant(l.ReturnedAt.Int64))
	} else {
		result.IsOverdue = l.DueAt < asOf
	}
	return result
}

func activity(a store.LendingActivity) *model.LendingActivity {
	return &model.LendingActivity{
		ID:         globalID("event", a.ID),
		Kind:       model.LendingActivityKind(a.Kind),
		OccurredAt: instant(a.OccurredAt),
		DueAt:      instant(a.DueAt),
		LoanID:     a.LoanID,
	}
}

func readOverview(
	ctx context.Context,
	s *store.Store,
	asOf int64,
) (*model.WorkshopOverview, error) {
	o, err := s.GetOverview(ctx, asOf)
	if err != nil {
		return nil, err
	}
	return &model.WorkshopOverview{
		ID:                             workshopID,
		EquipmentCount:                 int32(o.EquipmentCount),
		AvailableEquipmentCount:        int32(o.AvailableEquipmentCount),
		EquipmentUnderMaintenanceCount: int32(o.EquipmentUnderMaintenanceCount),
		MemberCount:                    int32(o.MemberCount),
		LoanCount:                      int32(o.LoanCount),
		ActiveLoanCount:                int32(o.ActiveLoanCount),
		OverdueLoanCount:               int32(o.OverdueLoanCount),
	}, nil
}
