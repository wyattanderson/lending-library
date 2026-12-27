package relay

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
)

// Node matches gqlgen's generated Node interface, including synthetic nodes.
type Node interface {
	IsNode()
	GetID() identity.NodeID
}

type lookup struct {
	prefix string
	load   func(context.Context, identity.NodeID) (Node, error)
}

// ProvideNode binds a typed loader to its source through Fx. Only a refetch
// creates a loader, in the same operation scope used by typed resolvers.
func ProvideNode[S comparable, K identity.Kind, T Node](
	byID loader.Factory[S, identity.ID[K], T],
) fx.Option {
	return fx.Provide(fx.Annotated{Group: "relay.nodes", Target: func(source S) lookup {
		var kind K
		return lookup{
			prefix: kind.Prefix(),
			load: func(ctx context.Context, id identity.NodeID) (Node, error) {
				return LoadByNodeID(ctx, id, byID(ctx, source).Load)
			},
		}
	}})
}

// Module indexes all ProvideNode registrations at startup.
var Module = fx.Module("relay", fx.Provide(newRegistry))

type registrations struct {
	fx.In
	Nodes []lookup `group:"relay.nodes"`
}

// Registry dispatches global IDs to typed lookups by prefix.
type Registry struct{ nodes map[string]lookup }

func newRegistry(p registrations) (*Registry, error) {
	nodes := make(map[string]lookup, len(p.Nodes))
	for _, n := range p.Nodes {
		if _, exists := nodes[n.prefix]; exists {
			return nil, fmt.Errorf("duplicate node loader for prefix %q", n.prefix)
		}
		nodes[n.prefix] = n
	}
	return &Registry{nodes: nodes}, nil
}

// Node returns null for unknown prefixes and missing rows.
func (r *Registry) Node(ctx context.Context, id identity.NodeID) (Node, error) {
	n, ok := r.nodes[id.Prefix]
	if !ok {
		return nil, nil
	}
	node, err := n.load(ctx, id)
	if errors.Is(err, loader.ErrNotFound) {
		return nil, nil
	}
	return node, err
}

// LoadByNodeID checks the node's kind before calling the typed loader.
func LoadByNodeID[K identity.Kind, T any](
	ctx context.Context,
	id identity.NodeID,
	load func(context.Context, identity.ID[K]) (T, error),
) (T, error) {
	local, err := identity.As[K](id)
	if err != nil {
		var zero T
		return zero, err
	}
	return load(ctx, local)
}
