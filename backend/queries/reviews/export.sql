-- name: ExportReviews :many
-- One page. The arguments are the last row of the previous page. Both start empty.
SELECT * FROM reviews
WHERE user_id = sqlc.arg(user_id)
  AND (kind, period_start) > (
    sqlc.arg(after_kind)::text,
    COALESCE(sqlc.narg(after_start)::date, '-infinity')
  )
ORDER BY kind, period_start
LIMIT sqlc.arg(max_rows);
