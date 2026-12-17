package loader_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vikstrous/dataloadgen"

	"github.com/wyattanderson/lending-library/internal/loader"
)

func TestIndexedLoader(t *testing.T) {
	type row struct {
		id   int
		name string
	}
	failure := errors.New("query failed")
	query := func(source string, _ context.Context, keys []int) ([]row, error) {
		if source == "offline" {
			return nil, failure
		}
		// A batch query can return a subset of the keys in a different order.
		var rows []row
		for _, id := range keys {
			if id != 2 {
				rows = append(rows, row{id, source})
			}
		}
		slices.Reverse(rows)
		return rows, nil
	}
	byID := loader.NewIndexed(query, func(r row) (int, string) {
		return r.id, r.name + strconv.Itoa(r.id)
	})
	ctx := loader.WithScope(t.Context())
	values, err := byID(ctx, "item").LoadAll(ctx, []int{1, 2, 3, 1})
	require.ErrorIs(t, err, dataloadgen.ErrNotFound)
	require.Equal(t, []string{"item1", "", "item3", "item1"}, values)
	_, err = byID(ctx, "offline").Load(ctx, 1)
	require.ErrorIs(t, err, failure)
}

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
