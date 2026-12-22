-- name: ListVisionItems :many
SELECT * FROM vision_items
WHERE user_id = sqlc.arg(user_id) AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (sqlc.narg(area_id)::uuid IS NULL OR area_id = sqlc.narg(area_id))
ORDER BY position, id;

-- name: ListActiveVisionItemIDs :many
SELECT id FROM vision_items WHERE user_id = $1 AND archived_at IS NULL;

-- name: GetVisionItem :one
SELECT * FROM vision_items WHERE user_id = $1 AND id = $2;

-- name: NextVisionPosition :one
SELECT (COALESCE(max(position), 0) + 1)::integer FROM vision_items
WHERE user_id = $1 AND archived_at IS NULL;

-- name: CreateVisionItem :one
INSERT INTO vision_items (user_id, area_id, title, description, image_url, position)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateVisionItem :one
-- A null argument keeps the stored value.
UPDATE vision_items
SET title = COALESCE(sqlc.narg(title)::text, title),
    description = COALESCE(sqlc.narg(description)::text, description),
    area_id = CASE WHEN sqlc.arg(set_area)::boolean THEN sqlc.narg(area_id)::uuid ELSE area_id END,
    image_url = CASE WHEN sqlc.arg(set_image_url)::boolean THEN sqlc.narg(image_url)::text ELSE image_url END,
    position = COALESCE(sqlc.narg(position)::integer, position),
    archived_at = CASE sqlc.narg(archived)::boolean
                      WHEN true THEN COALESCE(archived_at, statement_timestamp())
                      WHEN false THEN NULL
                      ELSE archived_at
                  END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: ReorderVisionItems :exec
UPDATE vision_items
SET position = array_position(sqlc.arg(ids)::uuid[], id), updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL;
