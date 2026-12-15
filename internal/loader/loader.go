// Package loader shares lazily created batch loaders within an operation.
package loader

import (
	"context"
	"sync"
	"time"

	"github.com/vikstrous/dataloadgen"
)

type scopeKey struct{}

type scope struct {
	mu        sync.Mutex
	instances map[instanceKey]any
}

type instanceKey struct {
	declaration any
	source      any
}

// WithScope starts a fresh loader cache shared by all descendants of ctx.
func WithScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, scopeKey{}, &scope{instances: make(map[instanceKey]any)})
}

// Factory returns the loader for a data source in the current scope.
type Factory[S comparable, K comparable, V any] func(context.Context, S) *dataloadgen.Loader[K, V]

// New declares a batch loader. Each declaration gets its own cache, even if
// two declarations use the same fetch function.
func New[S comparable, K comparable, V any](
	fetch func(context.Context, S, []K) (map[K]V, error),
) Factory[S, K, V] {
	return func(ctx context.Context, source S) *dataloadgen.Loader[K, V] {
		s := ctx.Value(scopeKey{}).(*scope)
		key := instanceKey{declaration: &fetch, source: source}
		s.mu.Lock()
		defer s.mu.Unlock()
		if cached, ok := s.instances[key]; ok {
			return cached.(*dataloadgen.Loader[K, V])
		}
		l := dataloadgen.NewMappedLoader(func(ctx context.Context, keys []K) (map[K]V, error) {
			return fetch(ctx, source, keys)
		}, dataloadgen.WithWait(time.Millisecond), dataloadgen.WithBatchCapacity(500))
		s.instances[key] = l
		return l
	}
}
