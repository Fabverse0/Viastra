-- name: ListAllLinks :many
SELECT source_type, source_id, target_type, target_id FROM links WHERE user_id = $1;
