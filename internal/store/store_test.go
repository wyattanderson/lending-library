package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func workshop(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workshop.db")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	pool, err := Open(path, noop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		migration, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = pool.ExecContext(t.Context(), string(migration))
		require.NoError(t, err, file)
	}
	_, err = pool.ExecContext(t.Context(), `
		INSERT INTO categories (id, name) VALUES (1, 'Power'), (2, 'Hand');
		INSERT INTO members (id, name) VALUES (1, 'Pat'), (2, 'Pat'), (3, 'Sam');
		INSERT INTO equipment (id, asset_tag, name, category_id) VALUES
		  (1, 'EQ-1', 'Drill', 1), (2, 'EQ-2', 'Drill', 1), (3, 'EQ-3', 'Saw', 2),
		  (4, 'EQ-4', 'Saw', 2), (5, 'EQ-5', 'Saw', 2), (6, 'EQ-6', 'Saw', 2);
	`)
	require.NoError(t, err)
	return NewStore(pool)
}

func TestLoanLifecycle(t *testing.T) {
	ctx := t.Context()
	s := workshop(t)
	due := time.Now().Add(time.Hour)
	change, err := s.CheckOut(ctx, 1, 1, due)
	require.NoError(t, err)
	id := change.Loan.ID
	assert.Equal(t, change.Loan.CheckedOutAt, change.Activity.OccurredAt)
	assert.Equal(t, due.UnixMicro(), change.Activity.DueAt)

	// Overdue is evaluated at read time and excludes the exact due instant.
	before, err := s.GetOverview(ctx, due.UnixMicro())
	require.NoError(t, err)
	assert.Zero(t, before.OverdueLoanCount)
	after, err := s.GetOverview(ctx, due.UnixMicro()+1)
	require.NoError(t, err)
	assert.Equal(t, GetOverviewRow{
		EquipmentCount: 6, AvailableEquipmentCount: 5, MemberCount: 3,
		LoanCount: 1, ActiveLoanCount: 1, OverdueLoanCount: 1,
	}, after)

	_, err = s.ExtendLoan(ctx, id, due)
	require.ErrorIs(t, err, ErrInvalidDueDate)
	extended, err := s.ExtendLoan(ctx, id, due.Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, due.Add(time.Hour).UnixMicro(), extended.Loan.DueAt)
	returned, err := s.ReturnLoan(ctx, id, sql.NullString{})
	require.NoError(t, err)
	assert.Equal(t, returned.Activity.OccurredAt, returned.Loan.ReturnedAt.Int64)
	_, err = s.ReturnLoan(ctx, id, sql.NullString{})
	require.ErrorIs(t, err, ErrAlreadyReturned)
	_, err = s.ExtendLoan(ctx, id, due.Add(2*time.Hour))
	require.ErrorIs(t, err, ErrAlreadyReturned)
	_, err = s.ReturnLoan(ctx, 100, sql.NullString{})
	require.ErrorIs(t, err, sql.ErrNoRows)

	events, err := s.RecentActivity(ctx, 10)
	require.NoError(t, err)
	assert.Equal(
		t,
		[]LendingActivity{returned.Activity, extended.Activity, change.Activity},
		events,
	)
	assert.Equal(t, "CHECKED_OUT", change.Activity.Kind)
	assert.Equal(t, "EXTENDED", extended.Activity.Kind)
	assert.Equal(t, "RETURNED", returned.Activity.Kind)
	totals, err := s.GetOverview(ctx, due.Add(2*time.Hour).UnixMicro())
	require.NoError(t, err)
	assert.Equal(
		t,
		GetOverviewRow{EquipmentCount: 6, AvailableEquipmentCount: 6, MemberCount: 3, LoanCount: 1},
		totals,
	)
	_, err = s.CheckOut(ctx, 1, 2, due)
	require.NoError(t, err)
}

func TestReturnConditionIsAtomic(t *testing.T) {
	ctx := t.Context()
	s := workshop(t)
	loan, err := s.CheckOut(ctx, 1, 1, time.Now().Add(time.Hour))
	require.NoError(t, err)

	_, err = s.ReturnLoan(ctx, loan.Loan.ID, sql.NullString{String: "INVALID", Valid: true})
	require.Error(t, err)
	current, err := s.GetLoan(ctx, loan.Loan.ID)
	require.NoError(t, err)
	assert.False(t, current.ReturnedAt.Valid)
	events, err := s.RecentActivity(ctx, 10)
	require.NoError(t, err)
	assert.Equal(t, []LendingActivity{loan.Activity}, events)

	_, err = s.ReturnLoan(
		ctx,
		loan.Loan.ID,
		sql.NullString{String: "UNDER_MAINTENANCE", Valid: true},
	)
	require.NoError(t, err)
	_, err = s.ReturnLoan(ctx, loan.Loan.ID, sql.NullString{String: "SERVICEABLE", Valid: true})
	require.ErrorIs(t, err, ErrAlreadyReturned)
	_, err = s.CheckOut(ctx, 1, 2, time.Now().Add(time.Hour))
	require.ErrorIs(t, err, ErrUnderMaintenance)
}

func TestLendingRules(t *testing.T) {
	ctx := t.Context()
	s := workshop(t)
	due := time.Now().Add(time.Hour)
	_, err := s.CheckOut(ctx, 1, 1, time.Now().Add(-time.Hour))
	require.ErrorIs(t, err, ErrInvalidDueDate)
	_, err = s.CheckOut(ctx, 99, 1, due)
	require.ErrorIs(t, err, sql.ErrNoRows)
	for i := int64(1); i <= 5; i++ {
		_, err = s.CheckOut(ctx, i, 1, due)
		require.NoError(t, err)
	}
	_, err = s.CheckOut(ctx, 6, 1, due)
	require.ErrorIs(t, err, ErrLoanLimit)
	_, err = s.SetMemberStatus(ctx, SetMemberStatusParams{ID: 1, Status: "SUSPENDED"})
	require.NoError(t, err)
	_, err = s.CheckOut(ctx, 6, 1, due)
	require.ErrorIs(t, err, ErrMemberSuspended)
	counts, err := s.ActiveLoanCountsByMemberIDs(ctx, []int64{1, 2})
	require.NoError(t, err)
	assert.ElementsMatch(t, []ActiveLoanCountsByMemberIDsRow{
		{MemberID: 1, ActiveLoanCount: 5}, {MemberID: 2},
	}, counts)

	edit := UpdateEquipmentParams{
		ID:        1,
		Condition: sql.NullString{String: "UNDER_MAINTENANCE", Valid: true},
	}
	_, err = s.UpdateEquipment(ctx, edit)
	require.ErrorIs(t, err, sql.ErrNoRows)
	edit.ID = 6
	item, err := s.UpdateEquipment(ctx, edit)
	require.NoError(t, err)
	assert.Equal(t, "Saw", item.Name)
	_, err = s.CheckOut(ctx, 6, 2, due)
	require.ErrorIs(t, err, ErrUnderMaintenance)
	_, err = s.UpdateEquipment(
		ctx,
		UpdateEquipmentParams{ID: 6, CategoryID: sql.NullInt64{Int64: 42, Valid: true}},
	)
	require.ErrorContains(t, err, "FOREIGN KEY")
}

func TestConcurrentCheckout(t *testing.T) {
	s := workshop(t)
	ctx := t.Context()
	results := make(chan error, 2)
	start := make(chan struct{})
	for member := range 2 {
		go func() {
			<-start
			_, err := s.CheckOut(ctx, 1, int64(member+1), time.Now().Add(time.Hour))
			results <- err
		}()
	}
	close(start)
	assert.ElementsMatch(t, []error{nil, ErrOnLoan}, []error{<-results, <-results})
	loans, err := s.CurrentLoansByEquipmentIDs(ctx, []int64{1, 2})
	require.NoError(t, err)
	require.Len(t, loans, 1)
	events, err := s.RecentActivity(ctx, 2)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, loans[0].ID, events[0].LoanID)
}

func TestActivityFailureRollsBackCheckout(t *testing.T) {
	ctx := t.Context()
	s := workshop(t)
	_, err := s.pool.ExecContext(
		ctx,
		`CREATE TRIGGER fail_activity BEFORE INSERT ON lending_activity
		BEGIN SELECT raise(ABORT, 'activity failure'); END`,
	)
	require.NoError(t, err)
	_, err = s.CheckOut(ctx, 1, 1, time.Now().Add(time.Hour))
	require.ErrorContains(t, err, "activity failure")
	loans, err := s.ActiveLoansByMemberIDs(ctx, []int64{1})
	require.NoError(t, err)
	assert.Empty(t, loans)
}

func TestDirectoryPagination(t *testing.T) {
	ctx := t.Context()
	s := workshop(t)
	firstID := sql.NullInt64{Int64: 1, Valid: true}
	members, err := s.ListMembers(
		ctx,
		ListMembersParams{AfterName: "Pat", AfterID: firstID, PageSize: 1},
	)
	require.NoError(t, err)
	require.Len(t, members, 1)
	assert.Equal(t, int64(2), members[0].ID)

	filter := ListEquipmentParams{
		Search:       "DRILL",
		CategoryID:   firstID,
		Availability: "AVAILABLE",
		PageSize:     1,
	}
	items, err := s.ListEquipment(ctx, filter)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, int64(1), items[0].ID)
	// The cursor still works after its row has left the filtered results.
	_, err = s.CheckOut(ctx, items[0].ID, 1, time.Now().Add(time.Hour))
	require.NoError(t, err)
	filter.AfterName, filter.AfterID = items[0].Name, firstID
	items, err = s.ListEquipment(ctx, filter)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, int64(2), items[0].ID)
	total, err := s.CountEquipment(
		ctx,
		CountEquipmentParams{Search: "eq-1", Availability: "ON_LOAN", CategoryID: firstID},
	)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
}

func TestLoanPaginationAndHistory(t *testing.T) {
	ctx := t.Context()
	s := workshop(t)
	_, err := s.pool.ExecContext(ctx, `
		INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at, returned_at)
		VALUES (1, 1, 1, 1, 3, 2), (2, 1, 2, 5, 8, NULL), (3, 2, 1, 5, 9, NULL)`)
	require.NoError(t, err)

	for filter, want := range map[string]int64{"ALL": 3, "ACTIVE": 2, "OVERDUE": 1, "RETURNED": 1} {
		total, err := s.CountLoans(ctx, CountLoansParams{LoanFilter: filter, AsOf: 9})
		require.NoError(t, err)
		assert.Equal(t, want, total, filter)
		loans, err := s.ListLoans(ctx, ListLoansParams{LoanFilter: filter, AsOf: 9, PageSize: 10})
		require.NoError(t, err)
		require.Len(t, loans, int(want), filter)
	}
	page, err := s.ListLoans(ctx, ListLoansParams{
		LoanFilter: "ALL", PageSize: 1, AfterTime: 5, AfterID: sql.NullInt64{Int64: 3, Valid: true},
	})
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, int64(2), page[0].ID)

	firstID := sql.NullInt64{Int64: 1, Valid: true}
	history, err := s.ListLoans(
		ctx,
		ListLoansParams{LoanFilter: "ALL", EquipmentID: firstID, PageSize: 10},
	)
	require.NoError(t, err)
	require.Len(t, history, 2)
	assert.Equal(t, page[0], history[0])
	assert.True(t, history[1].ReturnedAt.Valid)
	active, err := s.ListLoans(
		ctx,
		ListLoansParams{LoanFilter: "ACTIVE", MemberID: firstID, PageSize: 10},
	)
	require.NoError(t, err)
	require.Len(t, active, 1)
	assert.Equal(t, int64(3), active[0].ID)
}
