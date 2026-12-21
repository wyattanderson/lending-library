package main

import (
	"context"
	"database/sql"
	"math/rand/v2"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/lending"
)

const day = 24 * time.Hour

func (w *workshop) loans(ctx context.Context, now time.Time) error {
	rng := rand.New(rand.NewPCG(1, 2))
	nextItem := make(map[identity.EquipmentID]time.Time)
	nextMember := make(map[identity.MemberID]time.Time)

	// Keep the first drill overdue and its twin available. Give the first
	// borrower a full set of loans and leave others with room to borrow.
	rng.Shuffle(len(w.items)-2, func(i, j int) {
		w.items[i+2], w.items[j+2] = w.items[j+2], w.items[i+2]
	})
	for i := range 50 {
		item := w.items[i+1]
		if i == 0 {
			item = w.items[0]
		}
		member := w.members[0]
		if i >= lending.LoanLimit {
			member = w.members[1+(i-lending.LoanLimit)%30]
		}
		age := time.Duration(24+rng.IntN(120)) * time.Hour
		var extended time.Time
		switch {
		case i < 10:
			age = time.Duration(8+i) * day
		case i == 10:
			age = 12 * time.Minute
		case i == 11:
			extended = now.Add(-62 * time.Minute)
		}
		start := now.Add(-age)
		if err := w.loan(ctx, item, member, start, extended, time.Time{}); err != nil {
			return err
		}
		nextItem[item] = start
		if nextMember[member].IsZero() || start.Before(nextMember[member]) {
			nextMember[member] = start
		}
	}

	// Work backwards through three years of returns. Only assign an item or
	// borrower whose next checkout comes after this return.
	for i := range 5000 {
		end := now.Add(-28*time.Minute - time.Duration(i)*315*time.Minute)
		start := end.Add(-time.Duration(24+rng.IntN(216)) * time.Hour)
		item := reserve(rng, w.items, nextItem, start, end)
		member := reserve(rng, w.members, nextMember, start, end)
		var extended time.Time
		if i%7 == 0 {
			extended = start.Add(end.Sub(start) / 2)
		}
		if err := w.loan(ctx, item, member, start, extended, end); err != nil {
			return err
		}
	}
	return nil
}

func reserve[T comparable](rng *rand.Rand, ids []T, next map[T]time.Time, start, end time.Time) T {
	for _, i := range rng.Perm(len(ids)) {
		id := ids[i]
		if next[id].IsZero() || end.Before(next[id]) {
			next[id] = start
			return id
		}
	}
	panic("no free slot in fixture schedule")
}

func (w *workshop) loan(
	ctx context.Context,
	item identity.EquipmentID,
	member identity.MemberID,
	start, extended, end time.Time,
) error {
	id := identity.LoanID(ulid.MustNew(ulid.Timestamp(start), w.entropy))
	original := start.Add(7 * day)
	due := original
	if !extended.IsZero() {
		due = due.Add(7 * day)
	}
	returned := sql.NullInt64{Int64: end.UnixMicro(), Valid: !end.IsZero()}
	_, err := w.tx.ExecContext(ctx, `
		INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at, returned_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, item, member, start.UnixMicro(), due.UnixMicro(), returned)
	if err != nil {
		return err
	}
	event := func(kind string, at, deadline time.Time) error {
		eventID := identity.LendingActivityID(ulid.MustNew(ulid.Timestamp(at), w.entropy))
		_, err := w.tx.ExecContext(ctx, `
			INSERT INTO lending_activity (id, loan_id, kind, occurred_at, due_at)
			VALUES (?, ?, ?, ?, ?)`, eventID, id, kind, at.UnixMicro(), deadline.UnixMicro())
		return err
	}
	if err := event("CHECKED_OUT", start, original); err != nil {
		return err
	}
	if !extended.IsZero() {
		if err := event("EXTENDED", extended, due); err != nil {
			return err
		}
	}
	if !end.IsZero() {
		return event("RETURNED", end, due)
	}
	return nil
}
