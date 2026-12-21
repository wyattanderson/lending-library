package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/wyattanderson/lending-library/internal/identity"
)

//go:embed equipment.csv
var equipmentCSV string

//go:embed members.csv
var membersCSV string

type workshop struct {
	tx      *sql.Tx
	entropy *rand.ChaCha8
	items   []identity.EquipmentID
	members []identity.MemberID
}

func seed(ctx context.Context, db *sql.DB, now time.Time, reset bool) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if reset {
		_, err = tx.ExecContext(ctx, `
			DELETE FROM lending_activity;
			DELETE FROM loans;
			DELETE FROM equipment;
			DELETE FROM categories;
			DELETE FROM members;`)
		if err != nil {
			return err
		}
	} else {
		var populated bool
		err = tx.QueryRowContext(ctx, `
			SELECT EXISTS(SELECT 1 FROM categories) OR EXISTS(SELECT 1 FROM members)
			    OR EXISTS(SELECT 1 FROM equipment) OR EXISTS(SELECT 1 FROM loans)
			    OR EXISTS(SELECT 1 FROM lending_activity)`).Scan(&populated)
		if err != nil {
			return err
		}
		if populated {
			return errors.New("workshop already contains data, use --reset to replace it")
		}
	}

	w := workshop{tx: tx, entropy: rand.NewChaCha8([32]byte{})}
	if err := w.catalog(ctx, now.AddDate(-4, 0, 0)); err != nil {
		return err
	}
	if err := w.loans(ctx, now); err != nil {
		return err
	}
	return tx.Commit()
}

func records(data string) ([][]string, error) {
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = 2
	return r.ReadAll()
}

func (w *workshop) catalog(ctx context.Context, opened time.Time) error {
	tools, err := records(equipmentCSV)
	if err != nil {
		return err
	}
	categories := make(map[string]identity.CategoryID)
	var itemNumber int
	for _, tool := range tools {
		category, ok := categories[tool[0]]
		if !ok {
			id, err := ulid.New(ulid.Timestamp(opened), w.entropy)
			if err != nil {
				return err
			}
			category = identity.CategoryID(id)
			categories[tool[0]] = category
			if _, err := w.tx.ExecContext(
				ctx,
				"INSERT INTO categories (id, name) VALUES (?, ?)",
				category,
				tool[0],
			); err != nil {
				return err
			}
		}
		// Two individually tagged copies exercise pagination across identical names.
		for range 2 {
			tag := fmt.Sprintf("EQ-%d", 1042+itemNumber)
			itemNumber++
			id := identity.EquipmentID(ulid.MustNew(ulid.Timestamp(opened), w.entropy))
			condition := "SERVICEABLE"
			if itemNumber%17 == 0 {
				condition = "UNDER_MAINTENANCE"
			} else {
				w.items = append(w.items, id)
			}
			_, err := w.tx.ExecContext(ctx, `
				INSERT INTO equipment (id, asset_tag, name, category_id, condition)
				VALUES (?, ?, ?, ?, ?)`, id, tag, tool[1], category, condition)
			if err != nil {
				return err
			}
		}
	}

	people, err := records(membersCSV)
	if err != nil {
		return err
	}
	for _, person := range people {
		id := identity.MemberID(ulid.MustNew(ulid.Timestamp(opened), w.entropy))
		if _, err := w.tx.ExecContext(
			ctx,
			"INSERT INTO members (id, name, status) VALUES (?, ?, ?)",
			id,
			person[0],
			person[1],
		); err != nil {
			return err
		}
		if person[1] == "ACTIVE" {
			w.members = append(w.members, id)
		}
	}
	return nil
}
