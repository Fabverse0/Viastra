-- name: ExportNotes :many
-- One page. after_id is the last row of the previous page, or null.
SELECT id, title, body, frontmatter, created_at, updated_at, archived_at
FROM notes
WHERE user_id = sqlc.arg(user_id)
  AND id > COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: LocateNotes :many
SELECT id, title, archived_at FROM notes WHERE user_id = $1 ORDER BY id;
