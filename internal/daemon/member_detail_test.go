package daemon

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
)

const alexID = "mem_00000000000000000000000001"

type loanNode struct {
	ID, Status, CheckedOutAt, DueAt string
	IsOverdue                       bool
	ReturnedAt                      *string
	Equipment                       struct{ ID, Name, AssetTag string }
	Borrower                        struct{ ID, Name string }
}

type loanPage struct {
	TotalCount int
	Edges      []struct {
		Cursor string
		Node   loanNode
	}
	PageInfo struct {
		HasNextPage, HasPreviousPage bool
		StartCursor, EndCursor       string
	}
}

type memberDetail struct {
	ID                       string
	ActiveLoanCount          int
	ActiveLoans, LoanHistory *loanPage
}

func readMemberDetail(t *testing.T, body string) memberDetail {
	t.Helper()
	var result struct {
		Data   struct{ Node memberDetail }
		Errors []json.RawMessage
	}
	require.NoError(t, json.Unmarshal([]byte(body), &result))
	require.Empty(t, result.Errors, body)
	require.Equal(t, alexID, result.Data.Node.ID)
	return result.Data.Node
}

func TestMemberLoanPagination(t *testing.T) {
	db, run := workshopQuery(t, false)
	const document = `query Detail($id: ID!, $after: String) {
		node(id:$id) {
			id
			... on Member {
				activeLoanCount
				activeLoans(first:1, after:$after) { ...Page }
				loanHistory(first:1, after:$after) { ...Page }
			}
		}
	}
	fragment Page on LoanConnection {
		totalCount
		edges { cursor node { id status isOverdue checkedOutAt dueAt returnedAt } }
		pageInfo { hasNextPage hasPreviousPage startCursor endCursor }
	}`
	page := func(after string) memberDetail {
		t.Helper()
		vars := map[string]string{"id": alexID}
		if after != "" {
			vars["after"] = after
		}
		result := readMemberDetail(t, run(map[string]any{"query": document, "variables": vars},
			"MembersByIDs", "ActiveLoanCountsByMemberIDs", "ActiveLoansByMemberIDs",
			"LoanCountsByMemberIDs", "HistoryByMemberIDs"))
		require.NotNil(t, result.ActiveLoans)
		require.NotNil(t, result.LoanHistory)
		require.Equal(t, result.ActiveLoanCount, result.ActiveLoans.TotalCount)
		require.Equal(t, 3, result.LoanHistory.TotalCount)
		for _, connection := range []*loanPage{result.ActiveLoans, result.LoanHistory} {
			require.Equal(t, after != "", connection.PageInfo.HasPreviousPage)
			if len(connection.Edges) > 0 {
				require.Len(t, connection.Edges, 1)
				require.NotEmpty(t, connection.Edges[0].Cursor)
				require.Equal(t, connection.Edges[0].Cursor, connection.PageInfo.StartCursor)
				require.Equal(t, connection.Edges[0].Cursor, connection.PageInfo.EndCursor)
			}
		}
		return result
	}
	first := page("")
	require.Equal(t, 2, first.ActiveLoanCount)
	require.True(t, first.ActiveLoans.PageInfo.HasNextPage)
	require.Equal(t, first.ActiveLoans.Edges, first.LoanHistory.Edges)
	require.Len(t, first.ActiveLoans.Edges, 1)
	overdue := first.ActiveLoans.Edges[0].Node
	require.Equal(t, "lon_00000000000000000000000002", overdue.ID)
	require.Equal(t, "ACTIVE", overdue.Status)
	require.True(t, overdue.IsOverdue)
	require.Nil(t, overdue.ReturnedAt)
	require.Equal(t, "1970-01-01T00:00:00.000004Z", overdue.CheckedOutAt)
	require.Equal(t, "1970-01-01T00:00:00.000005Z", overdue.DueAt)

	// A return removes the boundary from active loans. The equal-time checkout
	// with the smaller ID must still come next on both connections.
	_, err := db.ExecContext(
		t.Context(),
		"UPDATE loans SET returned_at = 6 WHERE id = ?",
		identity.LoanID{15: 2},
	)
	require.NoError(t, err)
	second := page(first.ActiveLoans.PageInfo.EndCursor)
	require.Equal(t, 1, second.ActiveLoanCount)
	require.False(t, second.ActiveLoans.PageInfo.HasNextPage)
	require.True(t, second.LoanHistory.PageInfo.HasNextPage)
	require.Equal(t, second.ActiveLoans.Edges, second.LoanHistory.Edges)
	require.Len(t, second.ActiveLoans.Edges, 1)
	current := second.ActiveLoans.Edges[0].Node
	require.Equal(t, "lon_00000000000000000000000001", current.ID)
	require.False(t, current.IsOverdue)
	require.Equal(t, "2100-01-01T00:00:00Z", current.DueAt)

	last := page(second.LoanHistory.PageInfo.EndCursor)
	require.Empty(t, last.ActiveLoans.Edges)
	require.Empty(t, last.ActiveLoans.PageInfo.EndCursor)
	require.False(t, last.LoanHistory.PageInfo.HasNextPage)
	require.Len(t, last.LoanHistory.Edges, 1)
	returned := last.LoanHistory.Edges[0].Node
	require.Equal(t, "RETURNED", returned.Status)
	require.False(t, returned.IsOverdue)
	require.NotNil(t, returned.ReturnedAt)
	require.Equal(t, "1970-01-01T00:00:00.000003Z", *returned.ReturnedAt)
}

func TestMemberLoanBatches(t *testing.T) {
	db, run := workshopQuery(t, false)
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at, returned_at)
		VALUES (?, zeroblob(16), ?, 7, 8, 9)`, identity.LoanID{15: 4}, identity.MemberID{15: 2})
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"members":{"edges":[
		{"node":{"activeLoans":{"totalCount":2,"edges":[{"node":{"status":"ACTIVE"}}]},
			"loanHistory":{"totalCount":3,"pageInfo":{"hasNextPage":true}}}},
		{"node":{"activeLoans":{"totalCount":0,"edges":[]},
			"loanHistory":{"totalCount":1,"pageInfo":{"hasNextPage":false}}}},
		{"node":{"activeLoans":{"totalCount":0,"edges":[]},
			"loanHistory":{"totalCount":0,"pageInfo":{"hasNextPage":false}}}}
	]}}}`, run(map[string]any{"query": `{
		members { edges { node {
			activeLoans(first:1) { totalCount edges { node { status } } }
			loanHistory(first:1) { totalCount pageInfo { hasNextPage } }
		} } }
	}`}, "ListMembers", "ActiveLoanCountsByMemberIDs", "LoanCountsByMemberIDs",
		"ActiveLoansByMemberIDs", "HistoryByMemberIDs"))

	require.JSONEq(t, `{"data":{"member":{
		"activeLoans":{"totalCount":2},"loanHistory":{"totalCount":3},
		"zero":{"edges":[],"pageInfo":{"hasNextPage":true,"endCursor":null}},
		"one":{"edges":[{"node":{"status":"ACTIVE"}}]}
	}}}`, run(map[string]any{"query": `{
		member(id:"mem_00000000000000000000000001") {
			activeLoans { totalCount }
			loanHistory { totalCount }
			zero: loanHistory(first:0) { edges { cursor } pageInfo { hasNextPage endCursor } }
			one: loanHistory(first:1) { edges { node { status } } }
		}
	}`}, "MembersByIDs", "ActiveLoanCountsByMemberIDs", "LoanCountsByMemberIDs",
		"HistoryByMemberIDs", "HistoryByMemberIDs"))
}

func TestMemberLoanSelections(t *testing.T) {
	_, run := workshopQuery(t, false)
	require.JSONEq(t, `{"data":{"member":{
		"activeLoans":{"pageInfo":{"hasNextPage":false}},
		"loanHistory":{"edges":[{"node":{"equipment":{"name":"Drill"},"borrower":{"name":"Alex: Lee"}}}]}
	}}}`, run(map[string]any{"query": `{
		member(id:"mem_00000000000000000000000001") {
			activeLoans { pageInfo { hasNextPage } }
			loanHistory(first:1) { edges { node { equipment { name } borrower { name } } } }
		}
	}`}, "MembersByIDs", "ActiveLoansByMemberIDs", "HistoryByMemberIDs", "EquipmentByIDs"))

	require.JSONEq(t, `{"data":{
		"loan":{"status":"ACTIVE","equipment":{"name":"Drill"}},
		"item":{"assetTag":"A","category":{"name":"Tools"}}
	}}`, run(map[string]any{"query": `{
		loan: node(id:"lon_00000000000000000000000002") { ... on Loan { status equipment { name } } }
		item: node(id:"eqp_00000000000000000000000000") { ... on Equipment { assetTag category { name } } }
	}`}, "LoansByIDs", "EquipmentByIDs", "CategoriesByIDs"))
}

func TestMemberLoanPartialErrors(t *testing.T) {
	_, run := workshopQuery(t, false)
	for bad, path := range map[string][]string{
		`after:"broken"`: {"member", "loanHistory", "after"},
		"first:-1":       {"member", "loanHistory"},
	} {
		body := run(map[string]any{"query": `{
			member(id:"mem_00000000000000000000000001") {
				name activeLoans { totalCount } loanHistory(` + bad + `) { totalCount }
			}
		}`}, "MembersByIDs", "ActiveLoanCountsByMemberIDs")
		var result struct {
			Data   json.RawMessage
			Errors []struct{ Path []string }
		}
		require.NoError(t, json.Unmarshal([]byte(body), &result))
		require.Len(t, result.Errors, 1)
		require.Equal(t, path, result.Errors[0].Path)
		require.JSONEq(
			t,
			`{"member":{"name":"Alex: Lee","activeLoans":{"totalCount":2},"loanHistory":null}}`,
			string(result.Data),
		)
	}
}

type deferredPatch[T any] struct {
	Label  string
	Path   json.RawMessage
	Data   T
	Errors []json.RawMessage
}

func readPatches[T any](t *testing.T, rec *httptest.ResponseRecorder) (string, []deferredPatch[T]) {
	t.Helper()
	media, params, err := mime.ParseMediaType(rec.Header().Get("Content-Type"))
	require.NoError(t, err)
	require.Equal(t, "multipart/mixed", media)
	parts := multipart.NewReader(rec.Body, params["boundary"])
	initial, err := parts.NextPart()
	require.NoError(t, err)
	payload, err := io.ReadAll(initial)
	require.NoError(t, err)
	var patches []deferredPatch[T]
	for more := true; more; {
		part, err := parts.NextPart()
		require.NoError(t, err)
		var data struct {
			HasNext     bool
			Incremental []deferredPatch[T]
		}
		require.NoError(t, json.NewDecoder(part).Decode(&data))
		for _, patch := range data.Incremental {
			require.Empty(t, patch.Errors)
		}
		patches = append(patches, data.Incremental...)
		more = data.HasNext
	}
	return string(payload), patches
}

func TestMemberDetailRelay(t *testing.T) {
	db, post := workshopEndpoint(t, true)
	// One more checkout than the history fragment's page size, with a tie
	// at the page boundary.
	for i := byte(4); i <= 11; i++ {
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at, returned_at)
			VALUES (?, zeroblob(16), ?, 1, 2, 3)`, identity.LoanID{15: i}, identity.MemberID{15: 1})
		require.NoError(t, err)
	}
	vars := map[string]string{"id": alexID}
	rec := post("multipart/mixed; deferSpec=20220824, application/json",
		relayRequest(t, "membersDetailQuery", vars),
		"MembersByIDs", "ActiveLoanCountsByMemberIDs", "ActiveLoansByMemberIDs",
		"LoanCountsByMemberIDs", "HistoryByMemberIDs", "EquipmentByIDs")
	payload, patches := readPatches[memberDetail](t, rec)
	require.JSONEq(t, `{"data":{"node":{"__typename":"Member","id":"mem_00000000000000000000000001",
		"name":"Alex: Lee","status":"ACTIVE","activeLoanCount":2,
		"activeLoans":null,"loanHistory":null}},"hasNext":true}`, payload)

	// gqlgen can send either patch first or both in one part.
	var active, history *loanPage
	for _, patch := range patches {
		require.JSONEq(t, `["node"]`, string(patch.Path))
		if patch.Data.ActiveLoans != nil {
			require.Equal(t, "membersDetailQuery$defer$members_active", patch.Label)
			active = patch.Data.ActiveLoans
		}
		if patch.Data.LoanHistory != nil {
			require.Equal(t, "membersDetailQuery$defer$members_history", patch.Label)
			history = patch.Data.LoanHistory
		}
	}
	require.NotNil(t, active)
	require.Equal(t, 2, active.TotalCount)
	require.Len(t, active.Edges, 2)
	require.Equal(t, "Drill", active.Edges[0].Node.Equipment.Name)
	require.Equal(t, "B", active.Edges[1].Node.Equipment.AssetTag)
	require.Equal(t, alexID, active.Edges[1].Node.Borrower.ID)
	require.NotNil(t, history)
	require.Equal(t, 11, history.TotalCount)
	require.Len(t, history.Edges, 10)
	require.True(t, history.PageInfo.HasNextPage)
	require.NotEmpty(t, history.PageInfo.EndCursor)

	retry := readMemberDetail(
		t,
		post(
			"application/json",
			relayRequest(t, "membersActiveLoansQuery", vars),
			"MembersByIDs",
			"ActiveLoanCountsByMemberIDs",
			"ActiveLoansByMemberIDs",
			"EquipmentByIDs",
		).Body.String(),
	)
	require.Equal(t, active, retry.ActiveLoans)
	vars["after"] = history.PageInfo.EndCursor
	next := readMemberDetail(
		t,
		post(
			"application/json",
			relayRequest(t, "membersHistoryQuery", vars),
			"MembersByIDs",
			"LoanCountsByMemberIDs",
			"HistoryByMemberIDs",
			"EquipmentByIDs",
		).Body.String(),
	)
	require.NotNil(t, next.LoanHistory)
	require.Equal(t, 11, next.LoanHistory.TotalCount)
	require.False(t, next.LoanHistory.PageInfo.HasNextPage)
	require.Len(t, next.LoanHistory.Edges, 1)
	require.Equal(t, "lon_00000000000000000000000003", next.LoanHistory.Edges[0].Node.ID)
}
