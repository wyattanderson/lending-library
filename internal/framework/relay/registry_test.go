package relay_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
)

type exampleKind struct{}

func (exampleKind) Prefix() string { return "example" }

type (
	exampleID   = identity.ID[exampleKind]
	exampleNode struct{ relay.Record[exampleKind] }
)

func exampleByID() loader.Factory[*exampleNode, exampleID, *exampleNode] {
	return loader.New(
		func(_ context.Context, source *exampleNode, _ []exampleID) (map[exampleID]*exampleNode, error) {
			return map[exampleID]*exampleNode{source.DBID: source}, nil
		},
	)
}

func TestRegistry(t *testing.T) {
	item := &exampleNode{relay.NewRecord(exampleID{15: 1})}
	byID := exampleByID()
	var nodes *relay.Registry
	fxtest.New(t, relay.Module, fx.Supply(item), relay.ProvideNode(byID), fx.Populate(&nodes))
	ctx := loader.WithScope(t.Context())
	got, err := nodes.Node(ctx, item.ID())
	require.NoError(t, err)
	require.Same(t, item, got)
	require.False(t, byID(ctx, item).Prime(item.DBID, item))
	for _, id := range []identity.NodeID{{Prefix: "unknown"}, exampleID{}.NodeID()} {
		got, err := nodes.Node(ctx, id)
		require.NoError(t, err)
		require.Nil(t, got)
	}
}

func TestDuplicateNodePrefix(t *testing.T) {
	var nodes *relay.Registry
	app := fx.New(fx.NopLogger, relay.Module, fx.Supply(&exampleNode{}),
		relay.ProvideNode(exampleByID()), relay.ProvideNode(exampleByID()), fx.Populate(&nodes))
	require.ErrorContains(t, app.Err(), "duplicate node loader")
}

func TestLoadByNodeID(t *testing.T) {
	var calls []exampleID
	load := func(_ context.Context, id exampleID) (*exampleNode, error) {
		calls = append(calls, id)
		return &exampleNode{relay.NewRecord(id)}, nil
	}
	id := exampleID{15: 1}
	wrong := id.NodeID()
	wrong.Prefix = "other"
	item, err := relay.LoadByNodeID(t.Context(), wrong, load)
	require.Error(t, err)
	require.Nil(t, item)
	require.Empty(t, calls)

	item, err = relay.LoadByNodeID(t.Context(), id.NodeID(), load)
	require.NoError(t, err)
	require.Equal(t, id, item.DBID)
	require.Equal(t, []exampleID{id}, calls)
}
