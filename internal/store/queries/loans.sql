-- name: GetLoan :one
SELECT * FROM loans WHERE id = ?;

-- name: LoansByIDs :many
SELECT * FROM loans WHERE id IN (sqlc.slice('ids'));

-- name: CurrentLoansByEquipmentIDs :many
SELECT * FROM loans
WHERE returned_at IS NULL AND equipment_id IN (sqlc.slice('ids'));

-- name: ActiveLoansByMemberIDs :many
SELECT l.* FROM members p
CROSS JOIN loans l ON l.id IN (
  SELECT h.id FROM loans h
  WHERE h.member_id = p.id AND h.returned_at IS NULL
    AND (CAST(sqlc.narg(after_id) AS loan_id_blob) IS NULL OR (h.checked_out_at, h.id) < (CAST(sqlc.arg(after_time) AS INTEGER), sqlc.narg(after_id)))
  ORDER BY h.checked_out_at DESC, h.id DESC LIMIT sqlc.arg(page_size)
)
WHERE p.id IN (sqlc.slice('ids'))
ORDER BY l.checked_out_at DESC, l.id DESC;

-- name: ListLoans :many
SELECT * FROM loans
WHERE (CAST(sqlc.narg(equipment_id) AS equipment_id_blob) IS NULL OR equipment_id = sqlc.narg(equipment_id))
  AND (CAST(sqlc.narg(member_id) AS member_id_blob) IS NULL OR member_id = sqlc.narg(member_id))
  AND CASE CAST(sqlc.arg(loan_filter) AS TEXT)
    WHEN 'ALL' THEN true
    WHEN 'ACTIVE' THEN returned_at IS NULL
    WHEN 'RETURNED' THEN returned_at IS NOT NULL
    WHEN 'OVERDUE' THEN returned_at IS NULL AND due_at < sqlc.arg(as_of)
  END
  AND (CAST(sqlc.narg(after_id) AS loan_id_blob) IS NULL OR (checked_out_at, id) < (CAST(sqlc.arg(after_time) AS INTEGER), sqlc.narg(after_id)))
ORDER BY checked_out_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: CountLoans :one
SELECT count(*) FROM loans
WHERE (CAST(sqlc.narg(equipment_id) AS equipment_id_blob) IS NULL OR equipment_id = sqlc.narg(equipment_id))
  AND (CAST(sqlc.narg(member_id) AS member_id_blob) IS NULL OR member_id = sqlc.narg(member_id))
  AND CASE CAST(sqlc.arg(loan_filter) AS TEXT)
    WHEN 'ALL' THEN true
    WHEN 'ACTIVE' THEN returned_at IS NULL
    WHEN 'RETURNED' THEN returned_at IS NOT NULL
    WHEN 'OVERDUE' THEN returned_at IS NULL AND due_at < sqlc.arg(as_of)
  END;

-- name: insertLoan :one
INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: returnLoan :one
UPDATE loans SET returned_at = ? WHERE id = ? AND returned_at IS NULL RETURNING *;

-- name: extendLoan :one
UPDATE loans SET due_at = sqlc.arg(due_at)
WHERE id = sqlc.arg(id) AND returned_at IS NULL AND due_at < sqlc.arg(due_at)
RETURNING *;

-- name: insertActivity :one
INSERT INTO lending_activity (id, loan_id, kind, occurred_at, due_at)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: checkoutState :one
SELECT sqlc.embed(e), sqlc.embed(m),
  (SELECT count(*) FROM loans l WHERE l.equipment_id = e.id AND l.returned_at IS NULL) AS on_loan,
  (SELECT count(*) FROM loans l WHERE l.member_id = m.id AND l.returned_at IS NULL) AS active_count
FROM equipment e CROSS JOIN members m
WHERE e.id = sqlc.arg(equipment_id) AND m.id = sqlc.arg(member_id);

-- name: HistoryByEquipmentIDs :many
SELECT l.* FROM equipment p
CROSS JOIN loans l ON l.id IN (
  SELECT h.id FROM loans h
  WHERE h.equipment_id = p.id
    AND (CAST(sqlc.narg(after_id) AS loan_id_blob) IS NULL OR (h.checked_out_at, h.id) < (CAST(sqlc.arg(after_time) AS INTEGER), sqlc.narg(after_id)))
  ORDER BY h.checked_out_at DESC, h.id DESC LIMIT sqlc.arg(page_size)
)
WHERE p.id IN (sqlc.slice('ids'))
ORDER BY l.checked_out_at DESC, l.id DESC;

-- name: LoanCountsByEquipmentIDs :many
SELECT e.id AS equipment_id, count(l.id) AS total
FROM equipment e
LEFT JOIN loans l ON l.equipment_id = e.id
WHERE e.id IN (sqlc.slice('ids'))
GROUP BY e.id;

-- name: HistoryByMemberIDs :many
SELECT l.* FROM members p
CROSS JOIN loans l ON l.id IN (
  SELECT h.id FROM loans h
  WHERE h.member_id = p.id
    AND (CAST(sqlc.narg(after_id) AS loan_id_blob) IS NULL OR (h.checked_out_at, h.id) < (CAST(sqlc.arg(after_time) AS INTEGER), sqlc.narg(after_id)))
  ORDER BY h.checked_out_at DESC, h.id DESC LIMIT sqlc.arg(page_size)
)
WHERE p.id IN (sqlc.slice('ids'))
ORDER BY l.checked_out_at DESC, l.id DESC;

-- name: LoanCountsByMemberIDs :many
SELECT m.id AS member_id, count(l.id) AS total
FROM members m
LEFT JOIN loans l ON l.member_id = m.id
WHERE m.id IN (sqlc.slice('ids'))
GROUP BY m.id;
