-- name: RestoreLinks :copyfrom
INSERT INTO links (
    user_id, source_type, source_id, target_type, target_id, position
) VALUES ($1, $2, $3, $4, $5, $6);
