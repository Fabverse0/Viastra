-- name: ExportLogs :many
-- One page. after_date is the last row of the previous page, or null.
SELECT id, user_id, log_date, mood, mood_tags, note, gratitude, created_at, updated_at
FROM daily_logs
WHERE user_id = sqlc.arg(user_id)
  AND log_date > COALESCE(sqlc.narg(after_date)::date, '-infinity')
ORDER BY log_date
LIMIT sqlc.arg(max_rows);

-- name: LocateLogs :many
SELECT id, log_date FROM daily_logs WHERE user_id = $1 ORDER BY log_date;
