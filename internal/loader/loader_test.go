package loader_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/loader"
)

func TestScopeIsolation(t *testing.T) {
	fetch := func(_ context.Context, source string, keys []int) (map[int]string, error) {
		values := make(map[int]string, len(keys))
		for _, key := range keys {
			values[key] = source
		}
		return values, nil
	}
	byID := loader.New(fetch)
	ctx := loader.WithScope(t.Context())
	first := byID(ctx, "first")
	require.True(t, first.Prime(1, "cached"))

	child, cancel := context.WithCancel(ctx)
	defer cancel()
	require.Same(t, first, byID(child, "first"))
	require.NotSame(t, first, byID(loader.WithScope(ctx), "first"))
	require.NotSame(t, first, loader.New(fetch)(ctx, "first"))

	got, err := byID(ctx, "second").Load(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "second", got)
}

func TestConcurrentFirstUse(t *testing.T) {
	byID := loader.New(func(context.Context, int, []int) (map[int]int, error) {
		return nil, nil
	})
	ctx := loader.WithScope(t.Context())
	var wg sync.WaitGroup
	var primed atomic.Int32
	for i := range 16 {
		wg.Go(func() {
			if byID(ctx, 1).Prime(1, i) {
				primed.Add(1)
			}
		})
	}
	wg.Wait()
	// Only the first caller to prime a key succeeds on a shared loader.
	require.Equal(t, int32(1), primed.Load())
}
