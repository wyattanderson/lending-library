package graph

import (
	"context"
	"errors"
	"strings"

	"github.com/99designs/gqlgen/graphql"

	"github.com/wyattanderson/lending-library/internal/framework/batch"
	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/loader"
	"github.com/wyattanderson/lending-library/internal/framework/relay"
	"github.com/wyattanderson/lending-library/internal/graph/model"
	"github.com/wyattanderson/lending-library/internal/lending"
	"github.com/wyattanderson/lending-library/internal/store"
)

type equipmentResolver struct{ *resolverRoot }

func (r *resolverRoot) Equipment() EquipmentResolver { return equipmentResolver{r} }

func equipmentFromRow(row store.Equipment) *model.Equipment {
	return &model.Equipment{
		Record:     relay.NewRecord(row.ID),
		AssetTag:   row.AssetTag,
		Name:       row.Name,
		CategoryID: row.CategoryID,
		Condition:  model.EquipmentCondition(row.Condition),
	}
}

var equipmentByID = loader.NewIndexed(
	(*store.Queries).EquipmentByIDs,
	func(row store.Equipment) (lending.EquipmentID, *model.Equipment) {
		return row.ID, equipmentFromRow(row)
	},
)

var equipmentCategory = batch.By(categoryByID, func(e *model.Equipment) lending.CategoryID {
	return e.CategoryID
})

func (r equipmentResolver) Category(
	ctx context.Context,
	item *model.Equipment,
) (*model.Category, error) {
	return equipmentCategory.Load(ctx, r.db, item)
}

func (r queryResolver) EquipmentItem(
	ctx context.Context,
	id identity.NodeID,
) (*model.Equipment, error) {
	item, err := relay.LoadByNodeID(ctx, id, equipmentByID(ctx, r.db).Load)
	if errors.Is(err, loader.ErrNotFound) {
		return nil, nil
	}
	return item, err
}

func (r queryResolver) Equipment(
	ctx context.Context,
	search *string,
	categoryID *identity.NodeID,
	availability *model.EquipmentAvailability,
	first int32,
	after *store.ListEquipmentCursor,
) (*model.EquipmentConnection, error) {
	limit, err := relay.PageLimit(first)
	if err != nil {
		return nil, err
	}
	params := store.ListEquipmentParams{PageSize: limit}
	if search != nil {
		params.Search = strings.TrimSpace(*search)
	}
	if categoryID != nil {
		id, err := identity.As[lending.CategoryKind](*categoryID)
		if err != nil {
			return nil, err
		}
		params.CategoryID = &id
	}
	if availability != nil {
		params.Availability = availability.String()
	}
	if after != nil {
		params.SetAfter(*after)
	}

	conn := &model.EquipmentConnection{}
	if graphql.FieldRequested(ctx, "totalCount") {
		total, err := r.db.CountEquipment(ctx, store.CountEquipmentParams{
			Search:       params.Search,
			CategoryID:   params.CategoryID,
			Availability: params.Availability,
		})
		if err != nil {
			return nil, err
		}
		conn.TotalCount, err = graphql.UnmarshalInt32(total)
		if err != nil {
			return nil, err
		}
	}
	if !graphql.AnyFieldRequested(ctx, "edges", "pageInfo") {
		return conn, nil
	}

	rows, err := r.db.ListEquipment(ctx, params)
	if err != nil {
		return nil, err
	}
	byID := equipmentByID(ctx, r.db)
	build := func(row store.Equipment) *model.Equipment {
		item := equipmentFromRow(row)
		byID.Prime(row.ID, item)
		return item
	}
	conn.Edges, conn.PageInfo, err = relay.ForwardEdges(
		rows,
		first,
		after,
		build,
		store.Equipment.ListEquipmentCursor,
	)
	if err != nil {
		return nil, err
	}
	return conn, nil
}
