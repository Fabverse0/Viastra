-- name: ListCodingDays :many
SELECT day.id, day.day, day.last_active_at, COALESCE(sum(times.seconds), 0)::bigint AS seconds
FROM coding_days AS day LEFT JOIN coding_times AS times ON times.coding_day_id = day.id
WHERE day.user_id = $1 AND day.day BETWEEN sqlc.arg(from_day) AND sqlc.arg(to_day)
GROUP BY day.id ORDER BY day.day;

-- name: ListProjectTimes :many
SELECT times.project, sum(times.seconds)::bigint AS seconds
FROM coding_times AS times JOIN coding_days AS day ON day.id = times.coding_day_id
WHERE times.user_id = $1 AND day.day BETWEEN sqlc.arg(from_day) AND sqlc.arg(to_day)
GROUP BY times.project ORDER BY seconds DESC, times.project;

-- name: UpsertCodingDay :one
-- Also locks the day, so two runs cannot mix their numbers.
INSERT INTO coding_days (user_id, day, last_active_at) VALUES ($1, $2, $3)
ON CONFLICT (user_id, day) DO UPDATE SET last_active_at = excluded.last_active_at
RETURNING *;

-- name: ListCodingTimes :many
SELECT project, seconds FROM coding_times WHERE coding_day_id = $1 AND user_id = $2 ORDER BY project;

-- name: TouchCodingDay :exec
UPDATE coding_days SET updated_at = statement_timestamp() WHERE id = $1 AND user_id = $2;

-- name: DeleteCodingTimes :exec
-- The new numbers of the same day take their place at once.
DELETE FROM coding_times WHERE coding_day_id = $1 AND user_id = $2;

-- name: AddCodingTimes :copyfrom
INSERT INTO coding_times (coding_day_id, user_id, project, seconds) VALUES ($1, $2, $3, $4);
