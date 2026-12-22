-- name: ExportReviews :many
-- One page. The arguments are the last row of the previous page. Both start empty.
SELECT id, user_id, kind, period_start, content, next_focus, completed_at, created_at, updated_at
FROM reviews
WHERE user_id = sqlc.arg(user_id)
  AND (kind, period_start) > (
    sqlc.arg(after_kind)::text,
    COALESCE(sqlc.narg(after_start)::date, '-infinity')
  )
ORDER BY kind, period_start
LIMIT sqlc.arg(max_rows);

-- name: LocateReviews :many
SELECT id, kind, period_start FROM reviews WHERE user_id = $1 ORDER BY kind, period_start;
