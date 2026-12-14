-- name: ListCategories :many
SELECT * FROM categories ORDER BY name, id;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = ?;

-- name: CategoriesByIDs :many
SELECT * FROM categories WHERE id IN (sqlc.slice('ids'));

-- name: GetEquipment :one
SELECT * FROM equipment WHERE id = ?;

-- name: EquipmentByIDs :many
SELECT * FROM equipment WHERE id IN (sqlc.slice('ids'));

-- name: ListEquipment :many
SELECT e.* FROM equipment e
LEFT JOIN loans l ON l.equipment_id = e.id AND l.returned_at IS NULL
WHERE (CAST(sqlc.narg(category_id) AS category_id_blob) IS NULL OR e.category_id = sqlc.narg(category_id))
  AND (instr(lower(e.name), lower(CAST(sqlc.arg(search) AS TEXT))) > 0
    OR instr(lower(e.asset_tag), lower(sqlc.arg(search))) > 0)
  AND (CAST(sqlc.arg(availability) AS TEXT) = '' OR sqlc.arg(availability) =
    CASE WHEN l.id IS NOT NULL THEN 'ON_LOAN'
         WHEN e.condition = 'UNDER_MAINTENANCE' THEN 'UNDER_MAINTENANCE'
         ELSE 'AVAILABLE' END)
  AND (CAST(sqlc.narg(after_id) AS equipment_id_blob) IS NULL OR (e.name, e.id) > (CAST(sqlc.arg(after_name) AS TEXT), sqlc.narg(after_id)))
ORDER BY e.name, e.id
LIMIT sqlc.arg(page_size);

-- name: CountEquipment :one
SELECT count(*) FROM equipment e
LEFT JOIN loans l ON l.equipment_id = e.id AND l.returned_at IS NULL
WHERE (CAST(sqlc.narg(category_id) AS category_id_blob) IS NULL OR e.category_id = sqlc.narg(category_id))
  AND (instr(lower(e.name), lower(CAST(sqlc.arg(search) AS TEXT))) > 0
    OR instr(lower(e.asset_tag), lower(sqlc.arg(search))) > 0)
  AND (CAST(sqlc.arg(availability) AS TEXT) = '' OR sqlc.arg(availability) =
    CASE WHEN l.id IS NOT NULL THEN 'ON_LOAN'
         WHEN e.condition = 'UNDER_MAINTENANCE' THEN 'UNDER_MAINTENANCE'
         ELSE 'AVAILABLE' END);

-- name: UpdateEquipment :one
UPDATE equipment
SET name = coalesce(sqlc.narg(name), name),
    category_id = coalesce(CAST(sqlc.narg(category_id) AS category_id_blob), category_id),
    condition = coalesce(sqlc.narg(condition), condition)
WHERE equipment.id = sqlc.arg(id)
  AND (sqlc.narg(condition) IS NOT 'UNDER_MAINTENANCE' OR NOT EXISTS (
    SELECT 1 FROM loans WHERE loans.equipment_id = equipment.id AND returned_at IS NULL
  ))
RETURNING *;
