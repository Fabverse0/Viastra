-- name: GetLog :one
SELECT id, log_date, mood, mood_tags, note, gratitude, updated_at
FROM daily_logs WHERE user_id = $1 AND log_date = $2;

-- name: ListLogs :many
SELECT id, log_date, mood, mood_tags, note, gratitude, updated_at
FROM daily_logs
WHERE user_id = sqlc.arg(user_id) AND log_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
ORDER BY log_date;

-- name: SummarizeMood :one
SELECT count(*) AS days_recorded, COALESCE(round(avg(mood), 3), 0)::double precision AS average
FROM daily_logs
WHERE user_id = sqlc.arg(user_id) AND log_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
  AND mood IS NOT NULL;

-- name: SummarizeMoodByMonth :many
SELECT EXTRACT(MONTH FROM log_date)::integer AS month,
       count(*) AS days_recorded, round(avg(mood), 3)::double precision AS average
FROM daily_logs
WHERE user_id = sqlc.arg(user_id) AND log_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
  AND mood IS NOT NULL
GROUP BY 1;

-- name: LockLog :exec
SELECT pg_advisory_xact_lock(hashtextextended(
    'dailylog:write:' || sqlc.arg(user_id)::uuid::text || ':' ||
    (sqlc.arg(log_date)::date - DATE '2000-01-01')::text, 0
));

-- Updates only the fields sent by the caller.
-- name: UpsertLog :one
INSERT INTO daily_logs (user_id, log_date, mood, mood_tags, note, gratitude)
VALUES (
    sqlc.arg(user_id), sqlc.arg(log_date), sqlc.narg(mood),
    sqlc.arg(mood_tags), sqlc.arg(note), sqlc.arg(gratitude)
)
ON CONFLICT (user_id, log_date) DO UPDATE SET
    mood = CASE WHEN sqlc.arg(set_mood)::boolean THEN EXCLUDED.mood ELSE daily_logs.mood END,
    mood_tags = CASE WHEN sqlc.arg(set_mood_tags)::boolean THEN EXCLUDED.mood_tags ELSE daily_logs.mood_tags END,
    note = CASE WHEN sqlc.arg(set_note)::boolean THEN EXCLUDED.note ELSE daily_logs.note END,
    gratitude = CASE WHEN sqlc.arg(set_gratitude)::boolean THEN EXCLUDED.gratitude ELSE daily_logs.gratitude END,
    updated_at = statement_timestamp()
RETURNING id, log_date, mood, mood_tags, note, gratitude, updated_at;
