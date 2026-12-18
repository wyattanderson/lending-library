package daemon

import (
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
)

func addEquipment(t *testing.T, db *sql.DB) {
	t.Helper()
	other := identity.CategoryID{15: 1}
	_, err := db.ExecContext(
		t.Context(),
		"INSERT INTO categories (id,name) VALUES (?, 'Kits')",
		other,
	)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO equipment (id, asset_tag, name, category_id, condition) VALUES
			(?, 'EQ-A', 'Drill', zeroblob(16), 'SERVICEABLE'),
			(?, 'EQ-B', 'Drill', zeroblob(16), 'SERVICEABLE'),
			(?, 'EQ-C', 'Drill', ?, 'SERVICEABLE'),
			(?, 'EQ-D', 'Drill', zeroblob(16), 'UNDER_MAINTENANCE')`,
		identity.EquipmentID{15: 2}, identity.EquipmentID{15: 3},
		identity.EquipmentID{15: 4}, other, identity.EquipmentID{15: 5})
	require.NoError(t, err)
}

func TestEquipmentFiltersAndPagination(t *testing.T) {
	db, run := workshopQuery(t, false)
	addEquipment(t, db)
	const query = `query Page($after: String) {
		equipment(search:" eQ- ", categoryId:"cat_00000000000000000000000000",
			availability:AVAILABLE, first:1, after:$after) {
			totalCount edges { cursor node { assetTag availability currentLoan { id } } }
			pageInfo { hasNextPage hasPreviousPage endCursor }
		}
	}`
	body := map[string]any{"query": query}
	page := func() string {
		t.Helper()
		return run(body, "ListEquipment", "CountEquipment", "CurrentLoansByEquipmentIDs")
	}
	boundary, err := (store.Equipment{ID: identity.EquipmentID{15: 2}, Name: "Drill"}).ListEquipmentCursor().
		Encode()
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"equipment":{"totalCount":2,
		"edges":[{"cursor":"`+boundary+`","node":{"assetTag":"EQ-A","availability":"AVAILABLE","currentLoan":null}}],
		"pageInfo":{"hasNextPage":true,"hasPreviousPage":false,"endCursor":"`+boundary+`"}
	}}}`, page())

	// Checking out the boundary item must not skip the other drill with the same name.
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO loans (id,equipment_id,member_id,checked_out_at,due_at) VALUES (?, ?, ?, 6, 7)`,
		identity.LoanID{15: 4}, identity.EquipmentID{15: 2}, identity.MemberID{15: 3})
	require.NoError(t, err)
	body["variables"] = map[string]string{"after": boundary}
	last, err := (store.Equipment{ID: identity.EquipmentID{15: 3}, Name: "Drill"}).ListEquipmentCursor().
		Encode()
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"equipment":{"totalCount":1,
		"edges":[{"cursor":"`+last+`","node":{"assetTag":"EQ-B","availability":"AVAILABLE","currentLoan":null}}],
		"pageInfo":{"hasNextPage":false,"hasPreviousPage":true,"endCursor":"`+last+`"}
	}}}`, page())
	require.JSONEq(t, `{"data":{"equipment":{"totalCount":2}}}`, run(map[string]any{"query": `{
		equipment(search:"DriLL", availability:ON_LOAN) { totalCount }
	}`}, "CountEquipment"))
	require.JSONEq(t, `{"data":{"equipment":{"edges":[{"node":{
		"assetTag":"EQ-D","availability":"UNDER_MAINTENANCE","currentLoan":null
	}}]}}}`, run(map[string]any{"query": `{
		equipment(availability:UNDER_MAINTENANCE) { edges { node { assetTag availability currentLoan { id } } } }
	}`}, "ListEquipment"))
}

func TestEquipmentBatches(t *testing.T) {
	db, run := workshopQuery(t, false)
	addEquipment(t, db)
	_, err := db.ExecContext(t.Context(), "UPDATE loans SET member_id = ? WHERE id = ?",
		identity.MemberID{15: 3}, identity.LoanID{15: 1})
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"equipment":{"edges":[
		{"node":{"availability":"ON_LOAN","category":{"name":"Tools"},"loan":{
			"isOverdue":true,"borrower":{"name":"Alex: Lee"},"equipment":{"assetTag":"A"}}}},
		{"node":{"availability":"AVAILABLE","category":{"name":"Tools"},"loan":null}},
		{"node":{"availability":"AVAILABLE","category":{"name":"Tools"},"loan":null}},
		{"node":{"availability":"AVAILABLE","category":{"name":"Kits"},"loan":null}},
		{"node":{"availability":"UNDER_MAINTENANCE","category":{"name":"Tools"},"loan":null}},
		{"node":{"availability":"ON_LOAN","category":{"name":"Tools"},"loan":{
			"isOverdue":false,"borrower":{"name":"Sam"},"equipment":{"assetTag":"B"}}}}
	]}}}`, run(map[string]any{"query": `{
		equipment { edges { node {
			availability category { name }
			loan: currentLoan { isOverdue borrower { name } equipment { assetTag } }
		} } }
	}`}, "ListEquipment", "CategoriesByIDs", "CurrentLoansByEquipmentIDs", "MembersByIDs"))

	// Each parent gets its own lookahead, including the items with no history.
	require.JSONEq(t, `{"data":{"equipment":{"edges":[
		{"node":{"past":{"totalCount":2,"pageInfo":{"hasNextPage":true},"edges":[{"node":{"borrower":{"name":"Alex: Lee"}}}]}}},
		{"node":{"past":{"totalCount":0,"pageInfo":{"hasNextPage":false},"edges":[]}}},
		{"node":{"past":{"totalCount":0,"pageInfo":{"hasNextPage":false},"edges":[]}}},
		{"node":{"past":{"totalCount":0,"pageInfo":{"hasNextPage":false},"edges":[]}}},
		{"node":{"past":{"totalCount":0,"pageInfo":{"hasNextPage":false},"edges":[]}}},
		{"node":{"past":{"totalCount":1,"pageInfo":{"hasNextPage":false},"edges":[{"node":{"borrower":{"name":"Sam"}}}]}}}
	]}}}`, run(map[string]any{"query": `{
		equipment { edges { node {
			past: loanHistory(first:1) { totalCount pageInfo { hasNextPage } edges { node { borrower { name } } } }
		} } }
	}`}, "ListEquipment", "LoanCountsByEquipmentIDs", "HistoryByEquipmentIDs", "MembersByIDs"))
}

func TestEquipmentSelections(t *testing.T) {
	_, run := workshopQuery(t, false)
	require.JSONEq(
		t,
		`{"data":{"equipment":{"edges":[],"pageInfo":{"hasNextPage":true,"endCursor":null}}}}`,
		run(map[string]any{"query": `{
			equipment(first:0) { edges { node { availability currentLoan { id } } } pageInfo { hasNextPage endCursor } }
		}`}, "ListEquipment"),
	)
	require.JSONEq(t, `{"data":{"equipmentItem":null}}`, run(map[string]any{"query": `{
		equipmentItem(id:"eqp_00000000000000000000000009") { id }
	}`}, "EquipmentByIDs"))
	require.JSONEq(
		t,
		`{"data":{"equipmentItem":{"loanHistory":{"totalCount":2}}}}`,
		run(map[string]any{"query": `{
		equipmentItem(id:"eqp_00000000000000000000000000") { loanHistory { totalCount } }
	}`}, "EquipmentByIDs", "LoanCountsByEquipmentIDs"),
	)
	for arg, message := range map[string]string{
		`first:-1`: "first must be non-negative",
		`categoryId:"mem_00000000000000000000000001"`: "expected",
		`after:"bad"`: "invalid equipment cursor",
	} {
		require.Contains(
			t,
			run(map[string]any{"query": "{ equipment(" + arg + ") { totalCount } }"}),
			message,
		)
	}

	body := run(map[string]any{"query": `{
		equipmentItem(id:"eqp_00000000000000000000000000") {
			name currentLoan { status } loanHistory(after:"bad") { totalCount }
		}
	}`}, "EquipmentByIDs", "CurrentLoansByEquipmentIDs")
	var result struct {
		Data   json.RawMessage
		Errors []struct{ Path []string }
	}
	require.NoError(t, json.Unmarshal([]byte(body), &result))
	require.Len(t, result.Errors, 1)
	require.Equal(t, []string{"equipmentItem", "loanHistory", "after"}, result.Errors[0].Path)
	require.JSONEq(
		t,
		`{"equipmentItem":{"name":"Drill","currentLoan":{"status":"ACTIVE"},"loanHistory":null}}`,
		string(result.Data),
	)
}

func TestEquipmentRelay(t *testing.T) {
	db, post := workshopEndpoint(t, true)
	// The picker still needs its options when no item matches.
	filters := map[string]string{
		"q": "drill", "categoryId": "cat_00000000000000000000000000", "availability": "AVAILABLE",
	}
	empty := post(
		"application/json",
		relayRequest(t, "equipmentQuery", filters),
		"ListCategories",
		"ListEquipment",
	)
	require.JSONEq(t, `{"data":{
		"categories":[{"id":"cat_00000000000000000000000000","name":"Tools"}],
		"equipment":{"edges":[],"pageInfo":{"hasNextPage":false,"endCursor":null}}
	}}`, empty.Body.String())

	// The history boundary falls in a group of checkouts tied on time.
	for i := byte(4); i <= 12; i++ {
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at, returned_at)
			VALUES (?, zeroblob(16), ?, 1, 2, 3)`, identity.LoanID{15: i}, identity.MemberID{15: 1})
		require.NoError(t, err)
	}
	vars := map[string]string{"id": "eqp_00000000000000000000000000"}
	rec := post("multipart/mixed; deferSpec=20220824, application/json",
		relayRequest(t, "equipmentDetailQuery", vars),
		"EquipmentByIDs", "CategoriesByIDs", "CurrentLoansByEquipmentIDs",
		"MembersByIDs", "HistoryByEquipmentIDs", "LoanCountsByEquipmentIDs")
	type equipmentDetail struct {
		CurrentLoan *loanNode
		LoanHistory *loanPage
	}
	payload, patches := readPatches[equipmentDetail](t, rec)
	require.JSONEq(
		t,
		`{"data":{"node":{"__typename":"Equipment","id":"eqp_00000000000000000000000000",
		"name":"Drill","assetTag":"A","category":{"id":"cat_00000000000000000000000000","name":"Tools"},
		"condition":"SERVICEABLE","availability":"ON_LOAN","currentLoan":null,"loanHistory":null
	}},"hasNext":true}`,
		payload,
	)
	var current *loanNode
	var history *loanPage
	for _, patch := range patches {
		require.JSONEq(t, `["node"]`, string(patch.Path))
		switch patch.Label {
		case "equipmentDetailQuery$defer$equipment_current":
			current = patch.Data.CurrentLoan
		case "equipmentDetailQuery$defer$equipment_history":
			history = patch.Data.LoanHistory
		}
	}
	require.NotNil(t, current)
	require.Equal(t, alexID, current.Borrower.ID)
	require.True(t, current.IsOverdue)
	require.NotNil(t, history)
	require.Equal(t, 11, history.TotalCount)
	require.Len(t, history.Edges, 10)
	require.Equal(t, *current, history.Edges[0].Node)
	require.True(t, history.PageInfo.HasNextPage)
	require.NotEmpty(t, history.PageInfo.EndCursor)

	refetch := func(name string, queries ...string) equipmentDetail {
		t.Helper()
		rec := post("application/json", relayRequest(t, name, vars), queries...)
		var response struct {
			Data   struct{ Node equipmentDetail }
			Errors []json.RawMessage
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Empty(t, response.Errors)
		return response.Data.Node
	}
	retry := refetch(
		"equipmentCurrentLoanQuery",
		"EquipmentByIDs",
		"CurrentLoansByEquipmentIDs",
		"MembersByIDs",
	)
	require.Equal(t, current, retry.CurrentLoan)
	vars["after"] = history.PageInfo.EndCursor
	next := refetch(
		"equipmentHistoryQuery",
		"EquipmentByIDs",
		"HistoryByEquipmentIDs",
		"LoanCountsByEquipmentIDs",
		"MembersByIDs",
	)
	require.NotNil(t, next.LoanHistory)
	require.Equal(t, 11, next.LoanHistory.TotalCount)
	require.Len(t, next.LoanHistory.Edges, 1)
	require.False(t, next.LoanHistory.PageInfo.HasNextPage)
	require.Equal(t, "lon_00000000000000000000000003", next.LoanHistory.Edges[0].Node.ID)
}
