-- name: DeleteLinks :exec
DELETE FROM links WHERE user_id = $1 AND source_type = $2 AND source_id = $3;

-- name: InsertLinks :exec
-- The two arrays hold one target per position.
INSERT INTO links (user_id, source_type, source_id, target_type, target_id, position)
SELECT sqlc.arg(user_id)::uuid, sqlc.arg(source_type)::text, sqlc.arg(source_id)::uuid,
       (sqlc.arg(target_types)::text[])[position], target_id, position
FROM unnest(sqlc.arg(target_ids)::uuid[]) WITH ORDINALITY AS targets(target_id, position);

-- name: ListLinks :many
SELECT target_type, target_id FROM links
WHERE user_id = $1 AND source_type = $2 AND source_id = $3
ORDER BY position;

-- name: ListBacklinks :many
-- A UUIDv7 starts with the time, so the newest source comes first.
SELECT source_type, source_id FROM links
WHERE user_id = sqlc.arg(user_id) AND target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id)
ORDER BY source_id DESC
LIMIT sqlc.arg(max_rows);
