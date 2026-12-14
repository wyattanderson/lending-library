-- name: GetMember :one
SELECT * FROM members WHERE id = ?;

-- name: MembersByIDs :many
SELECT * FROM members WHERE id IN (sqlc.slice('ids'));

-- name: ListMembers :many
SELECT * FROM members
WHERE (instr(lower(name), lower(CAST(sqlc.arg(search) AS TEXT))) > 0 OR id = CAST(sqlc.narg(member_id) AS member_id_blob))
  AND (CAST(sqlc.narg(after_id) AS member_id_blob) IS NULL OR (name, id) > (CAST(sqlc.arg(after_name) AS TEXT), sqlc.narg(after_id)))
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: CountMembers :one
SELECT count(*) FROM members
WHERE instr(lower(name), lower(CAST(sqlc.arg(search) AS TEXT))) > 0 OR id = CAST(sqlc.narg(member_id) AS member_id_blob);

-- name: ActiveLoanCountsByMemberIDs :many
SELECT m.id AS member_id, count(l.id) AS active_loan_count
FROM members m
LEFT JOIN loans l ON l.member_id = m.id AND l.returned_at IS NULL
WHERE m.id IN (sqlc.slice('ids'))
GROUP BY m.id;

-- name: SetMemberStatus :one
UPDATE members SET status = ? WHERE id = ? RETURNING *;
