package graph

import (
	"context"

	"github.com/wyattanderson/lending-library/internal/graph/batch"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/loader"
	"github.com/wyattanderson/lending-library/internal/store"
)

type equipmentResolver struct{ *resolverRoot }

func (r *resolverRoot) Equipment() EquipmentResolver { return equipmentResolver{r} }

func equipmentFromRow(row store.Equipment) *model.Equipment {
	return &model.Equipment{
		RelayNode:  model.NewRelayNode(row.ID),
		AssetTag:   row.AssetTag,
		Name:       row.Name,
		CategoryID: row.CategoryID,
		Condition:  model.EquipmentCondition(row.Condition),
	}
}

var equipmentByID = loader.NewIndexed(
	(*store.Queries).EquipmentByIDs,
	func(row store.Equipment) (identity.EquipmentID, *model.Equipment) {
		return row.ID, equipmentFromRow(row)
	},
)

var equipmentCategory = batch.By(categoryByID, func(e *model.Equipment) identity.CategoryID {
	return e.CategoryID
})

func (r equipmentResolver) Category(
	ctx context.Context,
	item *model.Equipment,
) (*model.Category, error) {
	return equipmentCategory.Load(ctx, r.db, item)
}
