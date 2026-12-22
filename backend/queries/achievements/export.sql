-- name: ExportAchievements :many
-- One page. The argument is the last ID of the previous page, or null.
SELECT * FROM achievements
WHERE user_id = sqlc.arg(user_id)
  AND id > COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
ORDER BY id
LIMIT sqlc.arg(max_rows);
