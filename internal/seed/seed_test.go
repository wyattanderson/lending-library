package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/wyattanderson/lending-library/internal/framework/sqlite"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workshop.db")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	db, err := sqlite.Open(path, noop.NewTracerProvider())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	files, err := filepath.Glob("../store/migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		migration, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), string(migration))
		require.NoError(t, err)
	}
	return db
}

func TestSeed(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, seed(ctx, db, now, false))
	q := store.New(db)
	overview, err := q.GetOverview(ctx, now.UnixMicro())
	require.NoError(t, err)
	require.Equal(t, store.GetOverviewRow{
		EquipmentCount: 250, AvailableEquipmentCount: 186, EquipmentUnderMaintenanceCount: 14,
		MemberCount: 80, LoanCount: 5050, ActiveLoanCount: 50, OverdueLoanCount: 10,
	}, overview)
	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		require.NoError(t, db.QueryRowContext(ctx, query, args...).Scan(&n))
		return n
	}
	require.Equal(t, 12, count("SELECT count(*) FROM categories"))
	require.Equal(t, 4, count("SELECT count(*) FROM members WHERE status = 'SUSPENDED'"))
	require.Equal(t, lending.LoanLimit, count(`
		SELECT max(n) FROM (SELECT count(*) n FROM loans WHERE returned_at IS NULL GROUP BY member_id)`))
	require.Zero(t, count(`
		SELECT count(*) FROM loans l JOIN members m ON m.id = l.member_id
		JOIN equipment e ON e.id = l.equipment_id
		WHERE l.returned_at IS NULL AND (m.status != 'ACTIVE' OR e.condition != 'SERVICEABLE')`))
	require.Zero(t, count(`
		SELECT count(*) FROM (
			SELECT returned_at, lead(checked_out_at) OVER (
				PARTITION BY equipment_id ORDER BY checked_out_at
			) AS next_checkout FROM loans
		) WHERE next_checkout IS NOT NULL AND (returned_at IS NULL OR returned_at > next_checkout)`))
	require.Zero(t, count(`
		SELECT count(*) FROM (
			SELECT l.id FROM loans l LEFT JOIN lending_activity a ON a.loan_id = l.id
			GROUP BY l.id HAVING
				count(*) FILTER (WHERE kind = 'CHECKED_OUT' AND occurred_at = checked_out_at) != 1
				OR count(*) FILTER (WHERE kind = 'RETURNED' AND occurred_at = returned_at) != (returned_at IS NOT NULL)
				OR max(a.due_at) != l.due_at OR max(occurred_at) > coalesce(returned_at, ?)
		)`, now.UnixMicro()))
	events, err := q.RecentActivity(ctx, 3)
	require.NoError(t, err)
	require.Len(t, events, 3)
	require.Equal(t, "CHECKED_OUT", events[0].Kind)
	require.Equal(t, "RETURNED", events[1].Kind)
	require.Equal(t, "EXTENDED", events[2].Kind)

	require.NoError(t, seed(ctx, db, now, true))
	again, err := q.RecentActivity(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, events, again)
}

func TestSeedProtectsExistingData(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `
		INSERT INTO members (id, name) VALUES (zeroblob(16), 'Existing');
		CREATE TRIGGER reject_loan BEFORE INSERT ON loans BEGIN SELECT RAISE(ABORT, 'loan failed'); END;`)
	require.NoError(t, err)
	require.ErrorContains(t, seed(ctx, db, time.Now(), false), "--reset")
	require.ErrorContains(t, seed(ctx, db, time.Now(), true), "loan failed")
	var name string
	require.NoError(
		t,
		db.QueryRowContext(ctx, "SELECT name FROM members WHERE id = zeroblob(16)").Scan(&name),
	)
	require.Equal(t, "Existing", name)
	var n int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM equipment").Scan(&n))
	require.Zero(t, n)
}
