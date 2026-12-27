package graph_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/gqlserver"
	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/store"
)

// Exercise the generated executor. A hand-built FieldContext would continue
// to pass even if a gqlgen upgrade changed the Relay path or result types.
type catalog struct {
	graph.ResolverRoot
	borrowers graph.LoanResolver
	items     map[string][]*model.Equipment
	current   func(context.Context, *model.Equipment) (*model.Loan, error)
}

func (c catalog) Loan() graph.LoanResolver           { return c.borrowers }
func (c catalog) Query() graph.QueryResolver         { return catalogQuery{items: c.items} }
func (c catalog) Equipment() graph.EquipmentResolver { return itemFields{current: c.current} }

type catalogQuery struct {
	graph.QueryResolver
	items map[string][]*model.Equipment
}

func (q catalogQuery) Equipment(
	_ context.Context, search *string, _ *identity.NodeID, _ *model.EquipmentAvailability,
	_ int32, _ *store.ListEquipmentCursor,
) (*model.EquipmentConnection, error) {
	items := q.items[*search]
	edges := make([]*model.EquipmentEdge, len(items))
	for i, item := range items {
		edges[i] = &model.EquipmentEdge{Node: item}
	}
	return &model.EquipmentConnection{Edges: edges}, nil
}

type itemFields struct {
	graph.EquipmentResolver
	current func(context.Context, *model.Equipment) (*model.Loan, error)
}

func (r itemFields) CurrentLoan(ctx context.Context, item *model.Equipment) (*model.Loan, error) {
	return r.current(ctx, item)
}

func execute(ctx context.Context, t *testing.T, root graph.ResolverRoot, document string) string {
	t.Helper()
	handler := gqlserver.NewHandler(
		noop.NewTracerProvider(),
		gqlserver.PersistedQueries{},
		graph.NewExecutableSchema(graph.Config{Resolvers: root}),
	)
	payload, err := json.Marshal(map[string]string{"query": document})
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"/graphql",
		bytes.NewReader(payload),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.String()
}

func (c catalog) run(t *testing.T, document string) string {
	t.Helper()
	body := execute(t.Context(), t, c, document)
	var response struct{ Errors []json.RawMessage }
	require.NoError(t, json.Unmarshal([]byte(body), &response))
	require.Empty(t, response.Errors, body)
	return body
}

func TestRelaySiblingBatch(t *testing.T) {
	drill := &model.Equipment{AssetTag: "A"}
	saw := &model.Equipment{AssetTag: "B"}
	helmet := &model.Equipment{AssetTag: "C"}
	var mu sync.Mutex
	var calls [][]string
	loans := loader.New(
		func(_ context.Context, _ int, tags []string) (map[string]*model.Loan, error) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, tags)
			found := make(map[string]*model.Loan)
			for _, tag := range tags {
				if tag != "B" {
					found[tag] = &model.Loan{Status: model.LoanStatusActive}
				}
			}
			return found, nil
		},
	)
	current := batch.By(loans, func(e *model.Equipment) string { return e.AssetTag })
	c := catalog{
		items: map[string][]*model.Equipment{"left": {drill, saw}, "right": {saw, helmet}},
		current: func(ctx context.Context, item *model.Equipment) (*model.Loan, error) {
			loan, err := current.Load(ctx, 0, item)
			if errors.Is(err, loader.ErrNotFound) {
				return nil, nil
			}
			return loan, err
		},
	}

	body := c.run(t, `{ equipment(search:"left") { results: edges { item: node {
		tag: assetTag loan: currentLoan { status }
	} } } }`)
	require.JSONEq(t, `{"data":{"equipment":{"results":[
		{"item":{"tag":"A","loan":{"status":"ACTIVE"}}},
		{"item":{"tag":"B","loan":null}}
	]}}}`, body)
	require.Equal(
		t,
		[][]string{{"A", "B"}},
		calls,
		"gqlgen must expose the full sibling list, even with aliases",
	)

	calls = nil
	body = c.run(t, `{
		left: equipment(search:"left") { ...Rows }
		right: equipment(search:"right") { ...Rows }
	}
	fragment Rows on EquipmentConnection { edges { node { currentLoan { status } } } }`)
	require.JSONEq(t, `{"data":{
		"left":{"edges":[{"node":{"currentLoan":{"status":"ACTIVE"}}},{"node":{"currentLoan":null}}]},
		"right":{"edges":[{"node":{"currentLoan":null}},{"node":{"currentLoan":{"status":"ACTIVE"}}}]}
	}}`, body)
	// Either branch can reserve B first. Both must share even a cached miss.
	require.Len(t, calls, 2)
	require.ElementsMatch(t, []string{"A", "B", "C"}, append(calls[0], calls[1]...))
}
