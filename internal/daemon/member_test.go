package daemon

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/wyattanderson/lending-library/internal/config"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
	"github.com/wyattanderson/lending-library/ui"
)

func workshopQuery(
	t *testing.T,
	production bool,
) (*sql.DB, func(map[string]any, ...string) string) {
	t.Helper()
	db, post := workshopEndpoint(t, production)
	return db, func(body map[string]any, wantSQL ...string) string {
		t.Helper()
		return post("application/json", body, wantSQL...).Body.String()
	}
}

func workshopEndpoint(
	t *testing.T,
	production bool,
) (*sql.DB, func(string, map[string]any, ...string) *httptest.ResponseRecorder) {
	t.Helper()
	database, db := workshop(t)
	// The first two members tie on name. Only the first has loans, including
	// one overdue loan, one future loan and one return.
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO members (id, name, status) VALUES
			(?, 'Alex: Lee', 'SUSPENDED'), (?, 'Alex: Lee', 'ACTIVE'), (?, 'Sam', 'ACTIVE')`,
		identity.MemberID{15: 2}, identity.MemberID{15: 1}, identity.MemberID{15: 3})
	require.NoError(t, err)
	drill, saw := identity.EquipmentID{}, identity.EquipmentID{15: 1}
	alex := identity.MemberID{15: 1}
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO categories (id, name) VALUES (zeroblob(16), 'Tools');
		INSERT INTO equipment (id, asset_tag, name, category_id) VALUES
			(?, 'A', 'Drill', zeroblob(16)), (?, 'B', 'Saw', zeroblob(16))`, drill, saw)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at, returned_at) VALUES
			(?, ?, ?, 1, 2, 3), (?, ?, ?, 4, 5, NULL), (?, ?, ?, 4, 4102444800000000, NULL)`,
		identity.LoanID{15: 3}, drill, alex,
		identity.LoanID{15: 2}, drill, alex,
		identity.LoanID{15: 1}, saw, alex)
	require.NoError(t, err)

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { require.NoError(t, tp.Shutdown(context.Background())) })
	pool, err := store.Open(database.Path, tp)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	// Match daemon startup so concurrent root fields don't race to enable WAL.
	require.NoError(t, pool.PingContext(t.Context()))
	mux, err := newMux(config.Config{Production: production}, tp, testResolvers(t, store.New(pool)))
	require.NoError(t, err)

	return db, func(accept string, body map[string]any, wantSQL ...string) *httptest.ResponseRecorder {
		t.Helper()
		recorder.Reset()
		data, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/graphql",
			bytes.NewReader(data),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", accept)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var queries []string
		for _, span := range recorder.Ended() {
			if name, ok := strings.CutPrefix(span.Name(), "sqlite "); ok {
				queries = append(queries, name)
			}
		}
		require.ElementsMatch(t, wantSQL, queries, rec.Body.String())
		return rec
	}
}

type directoryPage struct {
	TotalCount int
	Edges      []struct {
		Cursor string
		Node   struct {
			ID              string
			Status          string
			ActiveLoanCount int
		}
	}
	PageInfo struct {
		StartCursor     string
		EndCursor       string
		HasNextPage     bool
		HasPreviousPage bool
	}
}

func readDirectoryPage(t *testing.T, body string) directoryPage {
	t.Helper()
	var response struct {
		Data   struct{ Members directoryPage }
		Errors []json.RawMessage
	}
	require.NoError(t, json.Unmarshal([]byte(body), &response))
	require.Empty(t, response.Errors, body)
	return response.Data.Members
}

func TestMemberPagination(t *testing.T) {
	db, run := workshopQuery(t, false)
	const document = `query Page($after: String) {
		members(first: 1, search: "LeE", after: $after) {
			totalCount
			edges { cursor node { id status activeLoanCount } }
			pageInfo { startCursor endCursor hasNextPage hasPreviousPage }
		}
	}`
	body := map[string]any{"query": document}
	page := func() directoryPage {
		t.Helper()
		result := readDirectoryPage(
			t,
			run(body, "ListMembers", "ActiveLoanCountsByMemberIDs", "CountMembers"),
		)
		require.Len(t, result.Edges, 1)
		require.NotEmpty(t, result.Edges[0].Cursor)
		require.Equal(t, result.Edges[0].Cursor, result.PageInfo.StartCursor)
		require.Equal(t, result.Edges[0].Cursor, result.PageInfo.EndCursor)
		return result
	}
	first := page()
	require.Equal(t, 2, first.TotalCount)
	require.True(t, first.PageInfo.HasNextPage)
	require.False(t, first.PageInfo.HasPreviousPage)
	require.Equal(t, "mem_00000000000000000000000001", first.Edges[0].Node.ID)
	require.Equal(t, "ACTIVE", first.Edges[0].Node.Status)
	require.Equal(t, 2, first.Edges[0].Node.ActiveLoanCount)

	body["variables"] = map[string]string{"after": first.PageInfo.EndCursor}
	last := page()
	require.Equal(t, 2, last.TotalCount)
	require.False(t, last.PageInfo.HasNextPage)
	require.True(t, last.PageInfo.HasPreviousPage)
	require.NotEqual(t, first.PageInfo.EndCursor, last.PageInfo.EndCursor)
	require.Equal(t, "mem_00000000000000000000000002", last.Edges[0].Node.ID)
	require.Equal(t, "SUSPENDED", last.Edges[0].Node.Status)
	require.Zero(t, last.Edges[0].Node.ActiveLoanCount)

	// The cursor must work even when its original row leaves the filter.
	_, err := db.ExecContext(
		t.Context(),
		"UPDATE members SET name = 'Zoe' WHERE id = ?",
		identity.MemberID{15: 1},
	)
	require.NoError(t, err)
	last.TotalCount = 1
	require.Equal(t, last, page())
	body["variables"] = map[string]string{"after": last.PageInfo.EndCursor}
	require.JSONEq(t, `{"data":{"members":{"totalCount":1,"edges":[],
		"pageInfo":{"startCursor":null,"endCursor":null,"hasNextPage":false,"hasPreviousPage":true}
	}}}`, run(body, "ListMembers", "CountMembers"))
}

func TestMemberSelections(t *testing.T) {
	_, run := workshopQuery(t, false)
	require.JSONEq(
		t,
		`{"data":{"members":{"totalCount":1,"edges":[{"node":{"status":"SUSPENDED"}}]}}}`,
		run(map[string]any{"query": `{
			members(search:"mem_00000000000000000000000002") { totalCount edges { node { status } } }
		}`}, "CountMembers", "ListMembers"),
	)
	require.JSONEq(t, `{"data":{"members":{"edges":[{"node":{"name":"Sam"}}]}}}`,
		run(map[string]any{"query": `{
			members(search:" sam ") { totalCount @skip(if:true) edges { node { name } } }
		}`}, "ListMembers"))
	require.JSONEq(t, `{"data":{"members":{"count":0}}}`,
		run(map[string]any{"query": `{
			members(search:"cat_00000000000000000000000001") { count: totalCount }
		}`}, "CountMembers"))
	require.JSONEq(
		t,
		`{"data":{"members":{"edges":[],"pageInfo":{"hasNextPage":true,"endCursor":null}}}}`,
		run(map[string]any{"query": `{
			members(first:0) { edges { node { activeLoanCount } } pageInfo { hasNextPage endCursor } }
		}`}, "ListMembers"),
	)
	require.JSONEq(t, `{"data":{
		"member":{"name":"Alex: Lee","activeLoanCount":2},
		"node":{"__typename":"Member","status":"ACTIVE","activeLoanCount":2}
	}}`, run(map[string]any{"query": `{
		member(id:"mem_00000000000000000000000001") { name activeLoanCount }
		node(id:"mem_00000000000000000000000001") { __typename ... on Member { status activeLoanCount } }
	}`}, "MembersByIDs", "ActiveLoanCountsByMemberIDs"))
	require.JSONEq(t, `{"data":{"node":null}}`, run(map[string]any{
		"query": `{ node(id:"mem_00000000000000000000000004") { id } }`,
	}, "MembersByIDs"))
	require.Contains(t, run(map[string]any{
		"query": `{ members(after:"broken") { edges { cursor } } }`,
	}), "invalid member cursor")
	require.Contains(t, run(map[string]any{
		"query": `{ members(first:-1) { totalCount } }`,
	}), "first must be non-negative")
}

func addDirectoryPage(t *testing.T, db *sql.DB) {
	t.Helper()
	for i := byte(4); i <= 11; i++ {
		_, err := db.ExecContext(
			t.Context(),
			"INSERT INTO members (id, name) VALUES (?, 'Taylor')",
			identity.MemberID{15: i},
		)
		require.NoError(t, err)
	}
}

func TestMemberPageQueryCount(t *testing.T) {
	db, run := workshopQuery(t, false)
	addDirectoryPage(t, db)
	got := readDirectoryPage(t, run(map[string]any{"query": `{
		members(first:10) {
			edges { cursor node { id activeLoanCount } }
			pageInfo { hasNextPage startCursor endCursor }
			totalCount
		}
	}`}, "ListMembers", "ActiveLoanCountsByMemberIDs", "CountMembers"))
	require.Equal(t, 11, got.TotalCount)
	require.Len(t, got.Edges, 10)
	require.True(t, got.PageInfo.HasNextPage)
	require.Equal(t, got.Edges[0].Cursor, got.PageInfo.StartCursor)
	require.Equal(t, got.Edges[9].Cursor, got.PageInfo.EndCursor)
	require.NotEqual(t, got.PageInfo.StartCursor, got.PageInfo.EndCursor)
	require.Equal(t, 2, got.Edges[0].Node.ActiveLoanCount)
	for _, edge := range got.Edges[1:] {
		require.Zero(t, edge.Node.ActiveLoanCount)
	}
}

func relayRequest(t *testing.T, name string, variables map[string]string) map[string]any {
	t.Helper()
	documents, err := loadQueries(ui.Assets, false)
	require.NoError(t, err)
	if documents == nil {
		t.Skip("run mise run ui:build to embed the Relay documents")
	}
	prefix := "query " + name
	for hash, document := range documents {
		if strings.HasPrefix(document, prefix+"(") || strings.HasPrefix(document, prefix+" {") {
			return map[string]any{
				"operationName": name,
				"variables":     variables,
				"extensions": map[string]any{
					"persistedQuery": map[string]any{"version": 1, "sha256Hash": hash},
				},
			}
		}
	}
	t.Fatalf("missing Relay operation %s", name)
	return nil
}

func TestMemberRelayQueries(t *testing.T) {
	db, run := workshopQuery(t, true)
	addDirectoryPage(t, db)
	request := func(name string, variables map[string]string) string {
		t.Helper()
		return run(relayRequest(t, name, variables), "ListMembers", "ActiveLoanCountsByMemberIDs")
	}
	first := readDirectoryPage(t, request("membersQuery", nil))
	require.Len(t, first.Edges, 10)
	require.True(t, first.PageInfo.HasNextPage)
	require.NotEmpty(t, first.PageInfo.EndCursor)
	next := readDirectoryPage(
		t,
		request("membersQuery", map[string]string{"after": first.PageInfo.EndCursor}),
	)
	require.Len(t, next.Edges, 1)
	require.False(t, next.PageInfo.HasNextPage)
	require.Equal(t, "mem_0000000000000000000000000B", next.Edges[0].Node.ID)
	require.JSONEq(t, `{"data":{"loanLimit":5,"members":{
		"edges":[{"node":{"id":"mem_00000000000000000000000002","name":"Alex: Lee","status":"SUSPENDED","activeLoanCount":0}}],
		"pageInfo":{"hasNextPage":false}
	}}}`, request("MemberPickerQuery", map[string]string{"search": "mem_00000000000000000000000002"}))
}
