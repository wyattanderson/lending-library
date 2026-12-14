-- name: GetOverview :one
SELECT
  (SELECT count(*) FROM equipment) AS equipment_count,
  (SELECT count(*) FROM equipment e WHERE condition = 'SERVICEABLE' AND NOT EXISTS (
    SELECT 1 FROM loans l WHERE l.equipment_id = e.id AND returned_at IS NULL
  )) AS available_equipment_count,
  (SELECT count(*) FROM equipment WHERE condition = 'UNDER_MAINTENANCE') AS equipment_under_maintenance_count,
  (SELECT count(*) FROM members) AS member_count,
  (SELECT count(*) FROM loans) AS loan_count,
  (SELECT count(*) FROM loans WHERE returned_at IS NULL) AS active_loan_count,
  (SELECT count(*) FROM loans WHERE returned_at IS NULL AND loans.due_at < sqlc.arg(as_of)) AS overdue_loan_count;

-- name: GetActivity :one
SELECT * FROM lending_activity WHERE id = ?;

-- name: RecentActivity :many
SELECT * FROM lending_activity ORDER BY occurred_at DESC, id DESC LIMIT ?;

-- name: ActivitiesByIDs :many
SELECT * FROM lending_activity WHERE id IN (sqlc.slice('ids'));

-- name: NextDueLoan :one
SELECT * FROM loans
WHERE returned_at IS NULL AND (due_at, id) > (CAST(sqlc.arg(after_due) AS INTEGER), CAST(sqlc.arg(after_id) AS INTEGER))
ORDER BY due_at, id LIMIT 1;
