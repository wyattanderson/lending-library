package relay

import (
	"errors"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/pagination"
)

// PageLimit reserves one extra row to determine hasNextPage without a count.
func PageLimit(first int32) (int64, error) {
	if first < 0 {
		return 0, errors.New("first must be non-negative")
	}
	return int64(first) + 1, nil
}

// ForwardEdges builds only the visible edges, in the order returned by SQL.
func ForwardEdges[R, N any, K identity.Kind, Key any](
	rows []R, first int32, after *pagination.Cursor[K, Key],
	node func(R) *N, cursor func(R) pagination.Cursor[K, Key],
) ([]*Edge[N], *PageInfo, error) {
	info := &PageInfo{HasPreviousPage: after != nil, HasNextPage: len(rows) > int(first)}
	if info.HasNextPage {
		rows = rows[:first]
	}
	edges := make([]*Edge[N], len(rows))
	for i, row := range rows {
		text, err := cursor(row).Encode()
		if err != nil {
			return nil, nil, err
		}
		edges[i] = &Edge[N]{Node: node(row), Cursor: text}
	}
	if len(edges) > 0 {
		info.StartCursor = &edges[0].Cursor
		info.EndCursor = &edges[len(edges)-1].Cursor
	}
	return edges, info, nil
}
