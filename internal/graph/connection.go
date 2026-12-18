package graph

import (
	"errors"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/pagination"
)

// pageLimit reserves one extra row to determine hasNextPage without a count.
func pageLimit(first int32) (int64, error) {
	if first < 0 {
		return 0, errors.New("first must be non-negative")
	}
	return int64(first) + 1, nil
}

// forwardEdges builds only the visible edges, in the order returned by SQL.
func forwardEdges[R, N any, K identity.Kind, Key any](
	rows []R, first int32, after *pagination.Cursor[K, Key],
	node func(R) *N, cursor func(R) pagination.Cursor[K, Key],
) ([]*model.Edge[N], *model.PageInfo, error) {
	info := &model.PageInfo{HasPreviousPage: after != nil, HasNextPage: len(rows) > int(first)}
	if info.HasNextPage {
		rows = rows[:first]
	}
	edges := make([]*model.Edge[N], len(rows))
	for i, row := range rows {
		text, err := cursor(row).Encode()
		if err != nil {
			return nil, nil, err
		}
		edges[i] = &model.Edge[N]{Node: node(row), Cursor: text}
	}
	if len(edges) > 0 {
		info.StartCursor = &edges[0].Cursor
		info.EndCursor = &edges[len(edges)-1].Cursor
	}
	return edges, info, nil
}
