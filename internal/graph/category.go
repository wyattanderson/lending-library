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

var categoryByID = loader.NewIndexed(
	(*store.Queries).CategoriesByIDs,
	func(row store.Category) (identity.CategoryID, *model.Category) {
		return row.ID, categoryFromRow(row)
	},
)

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
