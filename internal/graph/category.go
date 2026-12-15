package graph

import (
	"context"

	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

func categoryFromRow(row store.Category) *model.Category {
	return &model.Category{
		RelayNode: model.NewRelayNode(row.ID),
		Name:      row.Name,
	}
}

var categoryByID = loader.New(fetchCategories)

// TODO: Once more models have batch queries, compare their row conversion
// and indexing loops before extracting a shared helper.
func fetchCategories(
	ctx context.Context,
	db *store.Queries,
	ids []identity.CategoryID,
) (map[identity.CategoryID]*model.Category, error) {
	rows, err := db.CategoriesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[identity.CategoryID]*model.Category, len(rows))
	for _, row := range rows {
		result[row.ID] = categoryFromRow(row)
	}
	return result, nil
}

func (r queryResolver) Categories(ctx context.Context) ([]*model.Category, error) {
	rows, err := r.db.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	categories := make([]*model.Category, len(rows))
	byID := categoryByID(ctx, r.db)
	for i, row := range rows {
		categories[i] = categoryFromRow(row)
		byID.Prime(row.ID, categories[i])
	}
	return categories, nil
}
