package graph

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

type nodeRoot struct {
	ResolverRoot
	query QueryResolver
}

func (r nodeRoot) Query() QueryResolver { return r.query }

type nodeQuery struct {
	QueryResolver
	nodes map[identity.NodeID]model.Node
}

func (q nodeQuery) Node(_ context.Context, id identity.NodeID) (model.Node, error) {
	return q.nodes[id], nil
}

type equipmentLoader struct {
	calls []identity.EquipmentID
}

func (l *equipmentLoader) Load(
	_ context.Context,
	id identity.EquipmentID,
) (*model.Equipment, error) {
	l.calls = append(l.calls, id)
	item := &model.Equipment{}
	item.DBID = id
	return item, nil
}

func TestLoadByNodeID(t *testing.T) {
	var loader equipmentLoader
	id := identity.EquipmentID(ulid.Make())
	item, err := LoadByNodeID(t.Context(), identity.MemberID(id).NodeID(), loader.Load)
	require.Error(t, err)
	require.Nil(t, item)
	require.Empty(t, loader.calls)

	item, err = LoadByNodeID(t.Context(), id.NodeID(), loader.Load)
	require.NoError(t, err)
	require.Equal(t, id, item.DBID)
	require.Equal(t, []identity.EquipmentID{id}, loader.calls)
}

func TestInjectedNodeLoader(t *testing.T) {
	id := identity.EquipmentID(ulid.Make())
	item := &model.Equipment{RelayNode: model.NewRelayNode(id)}
	fetch := func(_ context.Context, _ *store.Queries, _ []identity.EquipmentID) (map[identity.EquipmentID]*model.Equipment, error) {
		return map[identity.EquipmentID]*model.Equipment{id: item}, nil
	}
	byID := loader.New(fetch)
	db := &store.Queries{}
	var root ResolverRoot
	fxtest.New(
		t,
		fx.Provide(newResolvers),
		fx.Supply(db, &store.LoanWriter{}),
		provideNode(byID),
		fx.Populate(&root),
	)

	ctx := loader.WithScope(t.Context())
	node, err := root.Query().Node(ctx, id.NodeID())
	require.NoError(t, err)
	require.Same(t, item, node)
	// A typed resolver sees the result cached by the generic node lookup.
	cached := byID(ctx, db)
	require.False(t, cached.Prime(id, item))
}

func TestDuplicateNodePrefix(t *testing.T) {
	_, err := newResolvers(resolverParams{Nodes: []nodeLookup{{prefix: "test"}, {prefix: "test"}}})
	require.ErrorContains(t, err, "duplicate node loader")
}

func TestGeneratedNodeIDs(t *testing.T) {
	row := store.Loan{
		ID:          identity.LoanID(ulid.MustParse("01ARZ3NDEKTSV4RRFFQ69G5FAV")),
		EquipmentID: identity.EquipmentID(ulid.Make()),
		MemberID:    identity.MemberID(ulid.Make()),
	}
	loan := &model.Loan{
		RelayNode:   model.NewRelayNode(row.ID),
		EquipmentID: row.EquipmentID,
		MemberID:    row.MemberID,
	}
	overview := &model.WorkshopOverview{ID: identity.SingletonID[identity.WorkshopOverviewKind]()}
	query := nodeQuery{nodes: map[identity.NodeID]model.Node{
		loan.GetID(): loan, overview.GetID(): overview,
	}}
	server := handler.New(NewExecutableSchema(Config{Resolvers: nodeRoot{query: query}}))
	server.AddTransport(transport.POST{})
	const body = `{
		"query":"query Nodes($a: ID!, $b: ID!) { a: node(id: $a) { __typename id } b: node(id: $b) { __typename id } }",
		"variables":{"a":"lon_01ARZ3NDEKTSV4RRFFQ69G5FAV","b":"ovw_00000000000000000000000000"}
	}`
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/graphql",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	require.JSONEq(t, `{"data":{
		"a":{"__typename":"Loan","id":"lon_01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		"b":{"__typename":"WorkshopOverview","id":"ovw_00000000000000000000000000"}
	}}`, rec.Body.String())
}
