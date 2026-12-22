-- name: ExportItems :many
-- One page. The arguments are the last row of the previous page, or null.
SELECT * FROM inbox_items
WHERE user_id = sqlc.arg(user_id)
  AND (created_at, id) > (
    COALESCE(sqlc.narg(after_created_at)::timestamptz, '-infinity'),
    COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
  )
ORDER BY created_at, id
LIMIT sqlc.arg(max_rows);
