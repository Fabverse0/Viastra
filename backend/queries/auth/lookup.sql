-- name: ListUsersByID :many
-- For jobs of other modules, so it is not limited to one user.
SELECT * FROM users WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND archived_at IS NULL;
