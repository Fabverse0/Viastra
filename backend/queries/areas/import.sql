-- name: ListAll :many
SELECT * FROM areas WHERE user_id = $1 ORDER BY position, id;

-- name: DeleteAreas :exec
-- Only for the untouched default areas, which an import replaces.
DELETE FROM areas WHERE user_id = $1;

-- name: RestoreAreas :copyfrom
INSERT INTO areas (
    id, user_id, name, color, icon, position, created_at, updated_at, archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
