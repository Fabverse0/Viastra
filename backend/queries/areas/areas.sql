-- name: LockAreas :exec
SELECT pg_advisory_xact_lock(hashtextextended('areas:' || sqlc.arg(user_id)::uuid::text, 0));

-- name: HasAreas :one
SELECT EXISTS (SELECT 1 FROM areas WHERE user_id = $1);

-- name: ListActive :many
SELECT * FROM areas WHERE user_id = $1 AND archived_at IS NULL
ORDER BY position;

-- name: ListArchived :many
SELECT * FROM areas WHERE user_id = $1 AND archived_at IS NOT NULL
ORDER BY archived_at DESC, id DESC;

-- name: ListNames :many
SELECT id, name FROM areas WHERE user_id = $1;

-- name: GetArea :one
SELECT * FROM areas WHERE user_id = $1 AND id = $2;

-- name: FindByName :one
-- Compares names as areas_active_name_idx does. An active area wins over archived ones.
SELECT * FROM areas
WHERE user_id = sqlc.arg(user_id) AND lower(name) = lower(sqlc.arg(name)::text)
ORDER BY (archived_at IS NOT NULL), position, id
LIMIT 1;

-- name: NextPosition :one
SELECT (COALESCE(max(position), 0) + 1)::integer FROM areas
WHERE user_id = $1 AND archived_at IS NULL;

-- name: CreateArea :one
INSERT INTO areas (user_id, name, color, icon, position)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateArea :one
UPDATE areas
SET name = $3, color = $4, icon = $5, position = $6,
    archived_at = CASE WHEN sqlc.arg(archived)::boolean
                       THEN COALESCE(archived_at, statement_timestamp()) END,
    updated_at = statement_timestamp()
WHERE user_id = $1 AND id = $2
RETURNING *;

-- name: Reorder :exec
UPDATE areas
SET position = array_position(sqlc.arg(ids)::uuid[], id),
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL;
