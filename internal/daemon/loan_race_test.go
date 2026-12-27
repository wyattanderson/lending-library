package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/wyattanderson/lending-library/internal/framework/sqlite"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

func TestCompetingLoanWrites(t *testing.T) {
	database, db := workshop(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `
		INSERT INTO categories (id,name) VALUES (zeroblob(16),'Tools');
		INSERT INTO members (id,name) VALUES (?, 'Alex'), (?, 'Sam')`,
		lending.MemberID{}, lending.MemberID{15: 1})
	require.NoError(t, err)
	var items [6]lending.EquipmentID
	for i := range items {
		items[i] = lending.EquipmentID{15: byte(i)}
		_, err = db.ExecContext(
			ctx,
			"INSERT INTO equipment (id,asset_tag,name,category_id) VALUES (?,?,'Drill',zeroblob(16))",
			items[i],
			items[i].String(),
		)
		require.NoError(t, err)
	}

	// Use independent pools, like two processes on the same workshop file.
	var writers [2]*store.LoanWriter
	for i := range writers {
		pool, err := sqlite.Open(database.Path, noop.NewTracerProvider())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })
		require.NoError(t, pool.PingContext(ctx))
		writers[i] = store.NewLoanWriter(pool)
	}
	type result struct {
		change store.LoanChange
		err    error
	}
	race := func(write func(int, *store.LoanWriter) (store.LoanChange, error), conflict error) store.Loan {
		t.Helper()
		start := make(chan struct{})
		results := make(chan result, 2)
		for i, w := range writers {
			go func() {
				<-start
				change, err := write(i, w)
				results <- result{change, err}
			}()
		}
		close(start)
		a, b := <-results, <-results
		if a.err != nil {
			a, b = b, a
		}
		require.NoError(t, a.err)
		require.ErrorIs(t, b.err, conflict)
		require.Empty(t, b.change)
		return a.change.Loan
	}

	tomorrow := time.Now().Add(24 * time.Hour)
	winner := race(func(i int, w *store.LoanWriter) (store.LoanChange, error) {
		return w.CheckOut(ctx, items[0], lending.MemberID{15: byte(i)}, tomorrow)
	}, lending.ErrOnLoan)
	closed := race(func(_ int, w *store.LoanWriter) (store.LoanChange, error) {
		return w.Return(ctx, winner.ID, nil)
	}, lending.ErrAlreadyReturned)
	require.True(t, closed.ReturnedAt.Valid)
	checkEvents(t, db, 2)

	for _, item := range items[:4] {
		_, err = writers[0].CheckOut(ctx, item, winner.MemberID, tomorrow)
		require.NoError(t, err)
	}
	active := race(func(i int, w *store.LoanWriter) (store.LoanChange, error) {
		return w.CheckOut(ctx, items[i+4], winner.MemberID, tomorrow)
	}, lending.ErrLoanLimit)
	var count int
	require.NoError(
		t,
		db.QueryRowContext(ctx, "SELECT count(*) FROM loans WHERE returned_at IS NULL").
			Scan(&count),
	)
	require.Equal(t, lending.LoanLimit, count)
	checkEvents(t, db, 7)

	later := tomorrow.Add(24 * time.Hour)
	extended := race(func(_ int, w *store.LoanWriter) (store.LoanChange, error) {
		return w.Extend(ctx, active.ID, later)
	}, lending.ErrInvalidDueDate)
	require.Equal(t, later.UnixMicro(), extended.DueAt)
	require.NoError(t, db.QueryRowContext(ctx,
		"SELECT count(*) FROM lending_activity WHERE kind='EXTENDED' AND loan_id=?", active.ID,
	).Scan(&count))
	require.Equal(t, 1, count)
}
