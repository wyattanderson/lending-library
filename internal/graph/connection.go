package graph

import (
	"errors"

	"github.com/wyattanderson/lending-library/internal/graph/model"
)

// pageLimit reserves one extra row to determine hasNextPage without a count.
func pageLimit(first int32) (int64, error) {
	if first < 0 {
		return 0, errors.New("first must be non-negative")
	}
	return int64(first) + 1, nil
}

// forwardEdges builds only the visible edges, in the order returned by SQL.
func forwardEdges[R, E any](
	rows []R, first int32, after *string, edge func(R) (E, *string),
) ([]E, *model.PageInfo) {
	info := &model.PageInfo{HasPreviousPage: after != nil, HasNextPage: len(rows) > int(first)}
	if info.HasNextPage {
		rows = rows[:first]
	}
	edges := make([]E, len(rows))
	for i, row := range rows {
		edges[i], info.EndCursor = edge(row)
		if i == 0 {
			info.StartCursor = info.EndCursor
		}
	}
	return edges, info
}
