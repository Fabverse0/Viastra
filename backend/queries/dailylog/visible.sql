-- name: ListLogTextFields :many
SELECT id, CASE WHEN strpos(note, '[[') > 0 THEN note ELSE '' END AS note, CASE WHEN strpos(gratitude, '[[') > 0 THEN gratitude ELSE '' END AS gratitude FROM daily_logs WHERE user_id = $1;

-- name: ListLogTextsAmong :many
-- Only the start of each text. The lengths tell whether something was cut off.
SELECT id, log_date, left(note, sqlc.arg(max_chars)::integer)::text AS note, left(gratitude, sqlc.arg(max_chars)::integer)::text AS gratitude,
       (length(note) > sqlc.arg(max_chars)::integer OR length(gratitude) > sqlc.arg(max_chars)::integer)::boolean AS truncated
FROM daily_logs
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[])
  AND log_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
  AND (note <> '' OR gratitude <> '')
ORDER BY log_date
LIMIT sqlc.arg(max_rows)::integer;

-- name: ListMoods :many
SELECT log_date, mood::smallint AS mood, mood_tags
FROM daily_logs
WHERE user_id = sqlc.arg(user_id) AND mood IS NOT NULL
  AND log_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY log_date;
