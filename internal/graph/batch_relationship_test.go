package graph_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
)

const currentLoans = `{ equipment(search:"items") { edges { node {
	assetTag loan: currentLoan { status }
} } } }`

func TestTwoProjectionsShareRows(t *testing.T) {
	// A kit is checked out if either its primary or its backup is on loan.
	// B is both a backup and a primary. Only C has an active loan.
	var mu sync.Mutex
	var calls [][]string
	counts := loader.New(func(_ context.Context, _ int, keys []string) (map[string]int, error) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, keys)
		return map[string]int{"A": 0, "B": 0, "C": 1}, nil
	})
	primary := batch.Value(counts, func(e *model.Equipment) string { return e.AssetTag })
	backup := batch.Value(counts, func(e *model.Equipment) string { return e.Name })
	c := catalog{
		items: map[string][]*model.Equipment{"items": {
			{AssetTag: "A", Name: "B"}, {AssetTag: "B", Name: "C"},
		}},
		current: func(ctx context.Context, item *model.Equipment) (*model.Loan, error) {
			a, err := primary.Load(ctx, 0, item)
			if err != nil {
				return nil, err
			}
			b, err := backup.Load(ctx, 0, item)
			if err != nil || a+b == 0 {
				return nil, err
			}
			return &model.Loan{Status: model.LoanStatusActive}, nil
		},
	}
	require.JSONEq(t, `{"data":{"equipment":{"edges":[
		{"node":{"assetTag":"A","loan":null}},
		{"node":{"assetTag":"B","loan":{"status":"ACTIVE"}}}
	]}}}`, c.run(t, currentLoans))
	require.Equal(t, [][]string{{"A", "B"}, {"C"}}, calls)
}

func TestConditionalAccess(t *testing.T) {
	type adminKey struct{}
	var mu sync.Mutex
	var calls [][]string
	loans := loader.New(
		func(_ context.Context, _ int, keys []string) (map[string]*model.Loan, error) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, keys)
			values := make(map[string]*model.Loan)
			for _, k := range keys {
				values[k] = &model.Loan{Status: model.LoanStatusActive}
			}
			return values, nil
		},
	)
	current := batch.By(loans, func(e *model.Equipment) string { return e.AssetTag }).
		When(func(_ context.Context, e *model.Equipment) (bool, error) {
			return e.Condition != model.EquipmentConditionUnderMaintenance, nil
		}).
		When(func(ctx context.Context, e *model.Equipment) (bool, error) {
			if e.Name == "restricted" && ctx.Value(adminKey{}) != true {
				return false, errors.New("access denied")
			}
			return true, nil
		})
	c := catalog{
		items: map[string][]*model.Equipment{"items": {
			{AssetTag: "A"},
			{
				AssetTag:  "B",
				Name:      "restricted",
				Condition: model.EquipmentConditionUnderMaintenance,
			},
			{AssetTag: "C", Name: "restricted"},
			{AssetTag: "D", Name: "restricted"},
		}},
		current: func(ctx context.Context, item *model.Equipment) (*model.Loan, error) {
			// A cached row must not bypass the check.
			loans(ctx, 0).Prime("D", &model.Loan{Status: model.LoanStatusActive})
			return current.Load(ctx, 0, item)
		},
	}

	body := execute(t.Context(), t, c, currentLoans)
	var response struct {
		Data   json.RawMessage
		Errors []struct {
			Path    json.RawMessage
			Message string
		}
	}
	require.NoError(t, json.Unmarshal([]byte(body), &response))
	require.JSONEq(t, `{"equipment":{"edges":[
		{"node":{"assetTag":"A","loan":{"status":"ACTIVE"}}},
		{"node":{"assetTag":"B","loan":null}},
		{"node":{"assetTag":"C","loan":null}},
		{"node":{"assetTag":"D","loan":null}}
	]}}`, string(response.Data))
	paths := make([]string, 0, len(response.Errors))
	for _, err := range response.Errors {
		require.Equal(t, "access denied", err.Message)
		paths = append(paths, string(err.Path))
	}
	require.ElementsMatch(
		t,
		[]string{`["equipment","edges",2,"node","loan"]`, `["equipment","edges",3,"node","loan"]`},
		paths,
	)
	require.Equal(t, [][]string{{"A"}}, calls)
	calls = nil

	admin := context.WithValue(t.Context(), adminKey{}, true)
	require.JSONEq(t, `{"data":{"equipment":{"edges":[
		{"node":{"assetTag":"A","loan":{"status":"ACTIVE"}}},
		{"node":{"assetTag":"B","loan":null}},
		{"node":{"assetTag":"C","loan":{"status":"ACTIVE"}}},
		{"node":{"assetTag":"D","loan":{"status":"ACTIVE"}}}
	]}}}`, execute(admin, t, c, currentLoans))
	require.Equal(t, [][]string{{"A", "C"}}, calls)

	calls = nil
	c.items["items"] = c.items["items"][1:2]
	require.JSONEq(
		t,
		`{"data":{"equipment":{"edges":[{"node":{"assetTag":"B","loan":null}}]}}}`,
		c.run(t, currentLoans),
	)
	require.Empty(t, calls)
}

type borrowers struct {
	graph.LoanResolver
	field *batch.Field[int, model.Loan, *model.Member]
}

func (b borrowers) Borrower(ctx context.Context, l *model.Loan) (*model.Member, error) {
	return b.field.Load(ctx, 0, l)
}

func TestOnlyReturnedRelationshipGroupsChildren(t *testing.T) {
	loans := loader.New(
		func(_ context.Context, _ int, keys []string) (map[string]*model.Loan, error) {
			out := make(map[string]*model.Loan)
			for _, k := range keys {
				out[k] = &model.Loan{MemberID: lending.MemberID{15: k[0]}}
			}
			return out, nil
		},
	)
	primary := batch.By(loans, func(e *model.Equipment) string { return e.AssetTag })
	secondary := batch.By(loans, func(e *model.Equipment) string { return e.Name })
	var mu sync.Mutex
	var calls [][]byte
	members := loader.New(
		func(_ context.Context, _ int, keys []byte) (map[byte]*model.Member, error) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, keys)
			out := make(map[byte]*model.Member)
			for _, k := range keys {
				out[k] = &model.Member{Name: string(k)}
			}
			return out, nil
		},
	)
	c := catalog{
		items: map[string][]*model.Equipment{"items": {
			{AssetTag: "A", Name: "B"}, {AssetTag: "B", Name: "C"},
		}},
		current: func(ctx context.Context, item *model.Equipment) (*model.Loan, error) {
			loan, err := primary.Load(ctx, 0, item)
			if err != nil {
				return nil, err
			}
			_, err = secondary.Load(ctx, 0, item)
			return loan, err
		},
		borrowers: borrowers{
			field: batch.By(members, func(l *model.Loan) byte { return l.MemberID[15] }),
		},
	}
	const query = `{equipment(search:"items"){edges{node{currentLoan{borrower{name}}}}}}`
	const want = `{"data":{"equipment":{"edges":[
		{"node":{"currentLoan":{"borrower":{"name":"A"}}}},
		{"node":{"currentLoan":{"borrower":{"name":"B"}}}}
	]}}}`
	require.JSONEq(t, want, c.run(t, query))
	require.Equal(t, [][]byte{{'A', 'B'}}, calls)

	// The first item now gets the same pointer from both relationships.
	// Its child must never request C from the unused relationship.
	c.items["items"][0].Name = "A"
	calls = nil
	require.JSONEq(t, want, c.run(t, query))
	require.ElementsMatch(t, []byte{'A', 'B'}, slices.Concat(calls...))
}

func TestAccessIsPerParentEvenWithSharedKey(t *testing.T) {
	// Two items belong to the same kit. Its loan is visible only on A.
	loans := loader.New(func(context.Context, int, []string) (map[string]*model.Loan, error) {
		return map[string]*model.Loan{"kit": {Status: model.LoanStatusActive}}, nil
	})
	kit := batch.By(loans, func(e *model.Equipment) string { return e.Name })
	visible := kit.When(func(_ context.Context, e *model.Equipment) (bool, error) {
		return e.AssetTag == "A", nil
	})
	c := catalog{
		items: map[string][]*model.Equipment{"items": {
			{AssetTag: "A", Name: "kit"}, {AssetTag: "B", Name: "kit"},
		}},
		current: func(ctx context.Context, item *model.Equipment) (*model.Loan, error) {
			// Populate the same selection with an unrestricted lookup first.
			if _, err := kit.Load(ctx, 0, item); err != nil {
				return nil, err
			}
			return visible.Load(ctx, 0, item)
		},
	}
	require.JSONEq(t, `{"data":{"equipment":{"edges":[
		{"node":{"assetTag":"A","loan":{"status":"ACTIVE"}}},
		{"node":{"assetTag":"B","loan":null}}
	]}}}`, c.run(t, currentLoans))
}
