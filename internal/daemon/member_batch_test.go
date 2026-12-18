package daemon

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
)

// Two nonempty connections with distinct items and categories force both
// hops to batch across pages. One member has no loans and one has lookahead.
func TestMemberNestedBatches(t *testing.T) {
	db, post := workshopEndpoint(t, false)
	run := func(request map[string]any, queries ...string) string {
		t.Helper()
		return post("application/json", request, queries...).Body.String()
	}
	category := identity.CategoryID{15: 1}
	item := identity.EquipmentID{15: 2}
	_, err := db.ExecContext(
		t.Context(),
		"INSERT INTO categories (id,name) VALUES (?, 'Safety')",
		category,
	)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO equipment (id,asset_tag,name,category_id) VALUES (?, 'C','Helmet',?)`, item, category)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO loans (id,equipment_id,member_id,checked_out_at,due_at) VALUES (?, ?, ?, 8, 9)`,
		identity.LoanID{15: 4}, item, identity.MemberID{15: 3})
	require.NoError(t, err)

	const query = `query Directory($includeItems: Boolean!) {
		members {
			items: edges { person: node {
				count: activeLoanCount
				current: activeLoans(first:1) {
					totalCount
					list: edges { loan: node {
						...Item @include(if:$includeItems)
						borrower { name }
					} }
				}
			} }
		}
	}
	fragment Item on Loan { item: equipment { name kind: category { name } } }`
	request := func(include bool) map[string]any {
		return map[string]any{"query": query, "variables": map[string]bool{"includeItems": include}}
	}
	require.JSONEq(t, `{"data":{"members":{"items":[
		{"person":{"count":2,"current":{"totalCount":2,"list":[{"loan":{
			"item":{"name":"Drill","kind":{"name":"Tools"}},"borrower":{"name":"Alex: Lee"}
		}}]}}},
		{"person":{"count":0,"current":{"totalCount":0,"list":[]}}},
		{"person":{"count":1,"current":{"totalCount":1,"list":[{"loan":{
			"item":{"name":"Helmet","kind":{"name":"Safety"}},"borrower":{"name":"Sam"}
		}}]}}}
	]}}}`, run(request(true), "ListMembers", "ActiveLoanCountsByMemberIDs", "ActiveLoansByMemberIDs", "EquipmentByIDs", "CategoriesByIDs"))
	body := run(
		request(false),
		"ListMembers",
		"ActiveLoanCountsByMemberIDs",
		"ActiveLoansByMemberIDs",
	)
	require.NotContains(t, body, `"errors"`)
	require.NotContains(t, body, `"item"`)

	// A deferred field still belongs to the selection that produced its
	// parents. Its equipment and category requests should each batch once.
	rec := post("multipart/mixed; deferSpec=20220824", map[string]any{"query": `{
		members { edges { node {
			name
			... @defer(label:"loans") {
				activeLoans(first:1) { edges { node { equipment { category { name } } } } }
			}
		} } }
	}`}, "ListMembers", "ActiveLoansByMemberIDs", "EquipmentByIDs", "CategoriesByIDs")
	_, patches := readPatches[memberDetail](t, rec)
	paths := make([]string, len(patches))
	for i, patch := range patches {
		require.Equal(t, "loans", patch.Label)
		require.NotNil(t, patch.Data.ActiveLoans)
		paths[i] = string(patch.Path)
	}
	require.ElementsMatch(t, []string{
		`["members","edges",0,"node"]`,
		`["members","edges",1,"node"]`,
		`["members","edges",2,"node"]`,
	}, paths)

	// Simulate an absent category in the read model. Only Sam's nullable
	// connection should fail, with gqlgen's full aliased path.
	_, err = db.ExecContext(t.Context(), "DELETE FROM categories WHERE id = ?", category)
	require.NoError(t, err)
	body = run(
		request(true),
		"ListMembers",
		"ActiveLoanCountsByMemberIDs",
		"ActiveLoansByMemberIDs",
		"EquipmentByIDs",
		"CategoriesByIDs",
	)
	var response struct {
		Errors []struct{ Path json.RawMessage }
		Data   struct {
			Members struct {
				Items []struct{ Person struct{ Current *loanPage } }
			}
		}
	}
	require.NoError(t, json.Unmarshal([]byte(body), &response))
	require.Len(t, response.Errors, 1, body)
	require.JSONEq(
		t,
		`["members","items",2,"person","current","list",0,"loan","item","kind"]`,
		string(response.Errors[0].Path),
	)
	require.Len(t, response.Data.Members.Items, 3)
	require.NotNil(t, response.Data.Members.Items[0].Person.Current)
	require.Nil(t, response.Data.Members.Items[2].Person.Current)
}

func TestMemberBatchPaths(t *testing.T) {
	_, run := workshopQuery(t, false)
	// Both aliases of the first page share a fetch. The same member reached
	// again through borrower has a different cursor and selection. The saw
	// is a lookahead row for the first page and only visible on the second.
	boundary := store.Loan{ID: identity.LoanID{15: 2}, CheckedOutAt: 4}
	after, err := boundary.ListLoansCursor().Encode()
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"members":{"edges":[{"node":{
		"preview":{"edges":[{"node":{"equipment":{"name":"Drill"}}}]},
		"same":{"edges":[{"node":{"borrower":{"activeLoans":{"edges":[
			{"node":{"equipment":{"name":"Saw"}}}
		]}}}}]}
	}}]}}}`, run(map[string]any{"variables": map[string]string{"after": after}, "query": `query Aliases($after: String!) {
		members(first:1) { edges { node {
			preview: activeLoans(first:1) { edges { node { equipment { name } } } }
			same: activeLoans(first:1) { edges { node {
				borrower { activeLoans(first:1, after:$after) { edges { node { equipment { name } } } } }
			} } }
		} } }
	}`}, "ListMembers", "ActiveLoansByMemberIDs", "ActiveLoansByMemberIDs", "EquipmentByIDs", "EquipmentByIDs"))
}
