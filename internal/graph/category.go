package graph

import (
	"context"

	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

func categoryFromRow(row store.Category) *model.Category {
	return &model.Category{
		Record: relay.NewRecord(row.ID),
		Name:   row.Name,
	}
}

var categoryByID = loader.NewIndexed(
	(*store.Queries).CategoriesByIDs,
	func(row store.Category) (lending.CategoryID, *model.Category) {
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
