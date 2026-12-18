package daemon

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
)

func TestLoanFilters(t *testing.T) {
	_, run := workshopQuery(t, false)
	const query = `query Directory($filter: LoanFilter! = ALL) {
		loans(filter:$filter) {
			totalCount edges { node { id status isOverdue } }
		}
	}`
	const overdue = `{"node":{"id":"lon_00000000000000000000000002","status":"ACTIVE","isOverdue":true}}`
	const current = `{"node":{"id":"lon_00000000000000000000000001","status":"ACTIVE","isOverdue":false}}`
	const returned = `{"node":{"id":"lon_00000000000000000000000003","status":"RETURNED","isOverdue":false}}`
	for _, test := range []struct {
		filter string
		want   string
	}{
		{"ALL", `{"totalCount":3,"edges":[` + overdue + `,` + current + `,` + returned + `]}`},
		{"ACTIVE", `{"totalCount":2,"edges":[` + overdue + `,` + current + `]}`},
		{"RETURNED", `{"totalCount":1,"edges":[` + returned + `]}`},
		{"OVERDUE", `{"totalCount":1,"edges":[` + overdue + `]}`},
	} {
		t.Run(test.filter, func(t *testing.T) {
			body := run(map[string]any{
				"query": query, "variables": map[string]string{"filter": test.filter},
			}, "ListLoans", "CountLoans")
			require.JSONEq(t, `{"data":{"loans":`+test.want+`}}`, body)
		})
	}
}

func readLoanPage(t *testing.T, body string) loanPage {
	t.Helper()
	var response struct {
		Data   struct{ Loans loanPage }
		Errors []json.RawMessage
	}
	require.NoError(t, json.Unmarshal([]byte(body), &response))
	require.Empty(t, response.Errors, body)
	return response.Data.Loans
}

func TestLoanPagination(t *testing.T) {
	db, run := workshopQuery(t, false)
	const query = `query Page($after: String) {
		loans(first:1, filter:ACTIVE, after:$after) {
			totalCount edges { cursor node { id } }
			pageInfo { hasNextPage hasPreviousPage startCursor endCursor }
		}
	}`
	page := func(vars map[string]string) loanPage {
		t.Helper()
		body := run(map[string]any{"query": query, "variables": vars}, "ListLoans", "CountLoans")
		return readLoanPage(t, body)
	}
	first := page(nil)
	require.Equal(t, 2, first.TotalCount)
	require.Len(t, first.Edges, 1)
	require.Equal(t, "lon_00000000000000000000000002", first.Edges[0].Node.ID)
	require.True(t, first.PageInfo.HasNextPage)
	require.False(t, first.PageInfo.HasPreviousPage)
	require.NotEmpty(t, first.Edges[0].Cursor)
	require.Equal(t, first.Edges[0].Cursor, first.PageInfo.StartCursor)
	require.Equal(t, first.Edges[0].Cursor, first.PageInfo.EndCursor)

	// Returning the boundary loan leaves another checkout at the same instant.
	_, err := db.ExecContext(
		t.Context(),
		"UPDATE loans SET returned_at = 6 WHERE id = ?",
		identity.LoanID{15: 2},
	)
	require.NoError(t, err)
	last := page(map[string]string{"after": first.PageInfo.EndCursor})
	require.Equal(t, 1, last.TotalCount)
	require.Len(t, last.Edges, 1)
	require.Equal(t, "lon_00000000000000000000000001", last.Edges[0].Node.ID)
	require.False(t, last.PageInfo.HasNextPage)
	require.True(t, last.PageInfo.HasPreviousPage)

	empty := page(map[string]string{"after": last.PageInfo.EndCursor})
	require.Equal(t, 1, empty.TotalCount)
	require.Empty(t, empty.Edges)
	require.Empty(t, empty.PageInfo.EndCursor)
	require.False(t, empty.PageInfo.HasNextPage)
	require.True(t, empty.PageInfo.HasPreviousPage)
	require.JSONEq(t, `{"data":{"loans":{"edges":[]}}}`, run(map[string]any{"query": `{
		loans(filter:OVERDUE) { edges { node { borrower { name } equipment { name } } } }
	}`}, "ListLoans"))
}

func TestLoanSelections(t *testing.T) {
	_, run := workshopQuery(t, false)
	require.JSONEq(t, `{"data":{"loans":{"count":3}}}`, run(map[string]any{
		"query": `{ loans { count: totalCount } }`,
	}, "CountLoans"))
	require.JSONEq(
		t,
		`{"data":{"loans":{"edges":[],"pageInfo":{"hasNextPage":true,"endCursor":null}}}}`,
		run(map[string]any{"query": `{
			loans(first:0) { edges { node { borrower { id } } } pageInfo { hasNextPage endCursor } }
		}`}, "ListLoans"),
	)
	require.JSONEq(
		t,
		`{"data":{"loan":{"status":"ACTIVE","isOverdue":true},"node":{"__typename":"Loan","isOverdue":true}}}`,
		run(map[string]any{"query": `{
			loan(id:"lon_00000000000000000000000002") { status isOverdue }
			node(id:"lon_00000000000000000000000002") { __typename ... on Loan { isOverdue } }
		}`}, "LoansByIDs"),
	)
	require.JSONEq(t, `{"data":{"loan":null}}`, run(map[string]any{
		"query": `{ loan(id:"lon_00000000000000000000000009") { id } }`,
	}, "LoansByIDs"))
	for field, message := range map[string]string{
		`loan(id:"mem_00000000000000000000000001") { id }`: "expected",
		`loans(first:-1) { totalCount }`:                   "first must be non-negative",
		`loans(after:"bad") { totalCount }`:                "invalid loan cursor",
	} {
		require.Contains(t, run(map[string]any{"query": "{" + field + "}"}), message)
	}
}

func TestLoanRelay(t *testing.T) {
	db, run := workshopQuery(t, true)
	// Exercise repeated items and borrowers alongside distinct ones.
	_, err := db.ExecContext(t.Context(), "UPDATE loans SET member_id = ? WHERE id = ?",
		identity.MemberID{15: 3}, identity.LoanID{15: 1})
	require.NoError(t, err)
	body := run(relayRequest(t, "loansQuery", nil), "ListLoans", "EquipmentByIDs", "MembersByIDs")
	edges := readLoanPage(t, body).Edges
	require.Len(t, edges, 3)
	require.Equal(t, "eqp_00000000000000000000000000", edges[0].Node.Equipment.ID)
	require.Equal(t, "Drill", edges[0].Node.Equipment.Name)
	require.Equal(t, alexID, edges[0].Node.Borrower.ID)
	require.True(t, edges[0].Node.IsOverdue)
	require.Equal(t, "Saw", edges[1].Node.Equipment.Name)
	require.Equal(t, "Sam", edges[1].Node.Borrower.Name)
	require.False(t, edges[1].Node.IsOverdue)
	require.Equal(t, edges[0].Node.Equipment, edges[2].Node.Equipment)
	require.Equal(t, edges[0].Node.Borrower, edges[2].Node.Borrower)
	require.NotNil(t, edges[2].Node.ReturnedAt)
	for _, edge := range edges {
		detail := run(relayRequest(t, "loansDetailQuery", map[string]string{"id": edge.Node.ID}),
			"LoansByIDs", "EquipmentByIDs", "MembersByIDs")
		var response struct {
			Data   struct{ Node loanNode }
			Errors []json.RawMessage
		}
		require.NoError(t, json.Unmarshal([]byte(detail), &response))
		require.Empty(t, response.Errors, detail)
		require.Equal(t, edge.Node, response.Data.Node)
	}
}
