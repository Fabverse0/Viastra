-- name: ListChanges :many
-- The changed occurrences of some events.
SELECT * FROM calendar_event_occurrences
WHERE user_id = sqlc.arg(user_id) AND event_id = ANY(sqlc.arg(event_ids)::uuid[])
ORDER BY event_id, occurrence_date;

-- name: ListChangesBetween :many
-- Those that the rule puts on these days, and those that were moved to them.
SELECT * FROM calendar_event_occurrences
WHERE user_id = sqlc.arg(user_id)
  AND (occurrence_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
       OR start_date <= sqlc.arg(to_date)::date AND end_date >= sqlc.arg(from_date)::date)
ORDER BY event_id, occurrence_date;

-- name: GetChange :one
SELECT * FROM calendar_event_occurrences WHERE user_id = $1 AND event_id = $2 AND occurrence_date = $3;

-- name: SaveChange :exec
INSERT INTO calendar_event_occurrences (user_id, event_id, occurrence_date, cancelled, start_date, end_date, start_time, end_time)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (event_id, occurrence_date) DO UPDATE
SET cancelled = EXCLUDED.cancelled, start_date = EXCLUDED.start_date, end_date = EXCLUDED.end_date,
    start_time = EXCLUDED.start_time, end_time = EXCLUDED.end_time, updated_at = statement_timestamp()
WHERE calendar_event_occurrences.user_id = EXCLUDED.user_id;

-- name: DeleteChanges :exec
-- They only say how an occurrence differs from the event. Without the row it does not.
DELETE FROM calendar_event_occurrences
WHERE user_id = sqlc.arg(user_id) AND event_id = sqlc.arg(event_id)
  AND occurrence_date = ANY(sqlc.arg(dates)::date[]);

-- name: TouchEvent :one
UPDATE calendar_events SET updated_at = statement_timestamp() WHERE user_id = $1 AND id = $2 RETURNING *;
