-- name: CountPeriodGoals :one
-- The goals that start from start_from to start_to and end on end_from or later.
SELECT count(*) FILTER (WHERE archived_at IS NULL AND status = 'active') AS active,
       count(*) FILTER (WHERE archived_at IS NULL AND status = 'paused') AS paused,
       count(*) FILTER (WHERE archived_at IS NULL AND status = 'completed') AS completed,
       count(*) FILTER (WHERE archived_at IS NULL AND status = 'cancelled') AS cancelled,
       count(*) FILTER (WHERE archived_at IS NOT NULL) AS archived
FROM goals
WHERE user_id = sqlc.arg(user_id)
  AND start_date BETWEEN sqlc.arg(start_from)::date AND sqlc.arg(start_to)::date
  AND end_date >= sqlc.arg(end_from)::date;

-- name: ListPeriodGoals :many
SELECT * FROM goals
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
  AND start_date BETWEEN sqlc.arg(start_from)::date AND sqlc.arg(start_to)::date
  AND end_date >= sqlc.arg(end_from)::date
ORDER BY start_date, created_at, id
LIMIT sqlc.arg(max_rows)::integer;
