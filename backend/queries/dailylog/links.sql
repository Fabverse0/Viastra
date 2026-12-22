-- name: LookUpLogs :many
SELECT id, log_date FROM daily_logs
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);
