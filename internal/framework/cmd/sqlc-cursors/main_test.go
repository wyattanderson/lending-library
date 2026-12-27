package main

import (
	"strings"
	"testing"

	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"github.com/stretchr/testify/require"
)

func historyQuery() *plugin.Query {
	column := func(name, typ string) *plugin.Column {
		return &plugin.Column{
			Name: name, OriginalName: name, NotNull: true,
			Type: &plugin.Identifier{Name: typ}, Table: &plugin.Identifier{Name: "loans"},
		}
	}
	id := column("after_id", "loan_id_blob")
	id.NotNull = false
	return &plugin.Query{
		Name: "History", Filename: "history.sql", Cmd: ":many",
		Text: `SELECT l.* FROM loans l WHERE l.id IN (
			SELECT h.id FROM loans h WHERE h.member_id = ?4 AND
			(CAST(?1 AS loan_id_blob) IS NULL OR (h.checked_out_at, h.id) < (CAST(?2 AS INTEGER), ?1))
			ORDER BY h.checked_out_at DESC, h.id DESC LIMIT ?3
		) ORDER BY l.checked_out_at DESC, l.id DESC`,
		Params: []*plugin.Parameter{
			{Number: 1, Column: id},
			{Number: 2, Column: column("after_time", "integer")},
			{Number: 3, Column: column("page_size", "integer")},
			{Number: 4, Column: column("member_id", "blob")},
		},
		Columns: []*plugin.Column{column("id", "blob"), column("checked_out_at", "integer")},
	}
}

func request(queries ...*plugin.Query) *plugin.GenerateRequest {
	return &plugin.GenerateRequest{
		PluginOptions: []byte(`{"package":"catalog","kinds":"example.org/domain"}`),
		Queries:       queries,
	}
}

func TestGenerate(t *testing.T) {
	q := historyQuery()
	req := request(&plugin.Query{Name: "Unpaged"}, q)
	resp, err := generate(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, resp.Files, 1)
	src := string(resp.Files[0].Contents)
	require.NotContains(t, src, "Unpaged")
	require.Contains(t, src, "package catalog")
	require.Contains(t, src, `kinds "example.org/domain"`)
	require.Contains(t, src, "type HistoryCursor = pagination.Cursor[kinds.LoanKind, int64]")
	require.Contains(t, src, "pagination.NewCursor(row.ID, row.CheckedOutAt)")
	require.Contains(t, src, "p.AfterTime = cursor.Key")
}

func TestCompoundKey(t *testing.T) {
	q := historyQuery()
	q.Text = strings.NewReplacer(
		"h.checked_out_at, h.id", "h.checked_out_at, h.due_at, h.id",
		"INTEGER), ?1", "INTEGER), ?5, ?1",
		"h.id DESC", "h.due_at DESC, h.id DESC",
		"l.id DESC", "l.due_at DESC, l.id DESC",
	).Replace(q.Text)
	q.Columns = append(q.Columns, &plugin.Column{
		Name: "due_at", OriginalName: "due_at", NotNull: true,
		Table: &plugin.Identifier{Name: "loans"}, Type: &plugin.Identifier{Name: "integer"},
	})
	q.Params = append(q.Params, &plugin.Parameter{Number: 5, Column: &plugin.Column{
		Name: "after_due", NotNull: true, Type: &plugin.Identifier{Name: "integer"},
	}})
	resp, err := generate(t.Context(), request(q))
	require.NoError(t, err)
	src := string(resp.Files[0].Contents)
	require.Contains(t, src, "type HistoryKey struct")
	require.Contains(t, src, "pagination.Cursor[kinds.LoanKind, HistoryKey]")
	require.Contains(t, src, "row.DueAt")
	require.Contains(t, src, "p.AfterTime = cursor.Key.CheckedOutAt")
	require.Contains(t, src, "p.AfterDue = cursor.Key.DueAt")
}

func TestInvalidKeysets(t *testing.T) {
	for _, tc := range []struct{ from, to, message string }{
		{"h.id DESC", "h.id ASC", "ORDER BY"},
		{"l.id DESC", "l.id ASC", "ORDER BY"},
		{"l.checked_out_at DESC", "l.due_at DESC", "ORDER BY"},
		{"h.id DESC", "h.id COLLATE NOCASE DESC", "ORDER BY"},
		{"LIMIT ?3", "", "LIMIT page_size"},
		{"IS NULL", "IS NOT NULL", "after_id IS NULL"},
		{") < (", ") <= (", "strict tuple"},
		{"INTEGER), ?1", "INTEGER)", "strict tuple"},
		{"INTEGER), ?1", "INTEGER), ?4", "after_id"},
		{"CAST(?2 AS INTEGER)", "?3", "after_ parameter"},
		{"checked_out_at", "missing", "result column"},
		{"h.checked_out_at", "abs(h.checked_out_at)", "plain ORDER BY"},
	} {
		t.Run(tc.to, func(t *testing.T) {
			q := historyQuery()
			q.Text = strings.ReplaceAll(q.Text, tc.from, tc.to)
			_, err := generate(t.Context(), request(q))
			require.ErrorContains(t, err, "history.sql: History:")
			require.ErrorContains(t, err, tc.message)
		})
	}
}

func TestNullableColumn(t *testing.T) {
	q := historyQuery()
	q.Columns[1].NotNull = false
	_, err := generate(t.Context(), request(q))
	require.ErrorContains(t, err, "non-null result column")
}
