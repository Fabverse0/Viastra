-- name: ListItems :many
-- An archived item is listed as archived, whether or not it was processed.
SELECT * FROM inbox_items
WHERE user_id = sqlc.arg(user_id)
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (sqlc.arg(archived)::boolean OR (processed_at IS NOT NULL) = sqlc.arg(processed)::boolean)
  AND (created_at, id) < (sqlc.arg(before_created_at)::timestamptz, sqlc.arg(before_id)::uuid)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: CountPendingItems :one
SELECT count(*) FROM inbox_items
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL AND processed_at IS NULL;

-- name: CreateItem :one
INSERT INTO inbox_items (user_id, content)
VALUES ($1, $2)
RETURNING *;

-- name: LockItem :one
SELECT * FROM inbox_items
WHERE user_id = $1 AND id = $2
FOR UPDATE;

-- name: UpdateItem :one
UPDATE inbox_items
SET content = sqlc.arg(content),
    archived_at = CASE WHEN sqlc.arg(archived)::boolean THEN COALESCE(archived_at, statement_timestamp()) END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: MarkProcessed :one
UPDATE inbox_items
SET result_type = sqlc.arg(result_type)::text,
    result_id = sqlc.arg(result_id)::uuid,
    processed_at = statement_timestamp(),
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;
