-- name: HasData :one
SELECT EXISTS (SELECT 1 FROM inbox_items WHERE user_id = $1);

-- name: RestoreItems :copyfrom
INSERT INTO inbox_items (
    id, user_id, content, source, result_type, result_id, processed_at, created_at, updated_at,
    archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
