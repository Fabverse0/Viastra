-- name: ListEvents :many
SELECT * FROM calendar_events
WHERE user_id = sqlc.arg(user_id)
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (updated_at, id) < (sqlc.arg(after_updated_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: GetEvent :one
SELECT * FROM calendar_events WHERE user_id = $1 AND id = $2;

-- name: CreateEvent :one
INSERT INTO calendar_events (user_id, area_id, title, notes, starts_at, ends_at, start_date, end_date,
                             start_time, end_time, recurrence_rule)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: UpdateEvent :one
UPDATE calendar_events
SET area_id = sqlc.narg(area_id), title = sqlc.arg(title), notes = sqlc.arg(notes),
    starts_at = sqlc.narg(starts_at), ends_at = sqlc.narg(ends_at),
    start_date = sqlc.narg(start_date), end_date = sqlc.narg(end_date),
    start_time = sqlc.narg(start_time), end_time = sqlc.narg(end_time), recurrence_rule = sqlc.narg(recurrence_rule),
    archived_at = CASE WHEN sqlc.arg(archived)::boolean
                       THEN COALESCE(archived_at, statement_timestamp()) END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: ListEventsBetween :many
-- What goes on between two instants, or on the whole days that they bound. Every
-- repeating event is in it, because an occurrence can be moved to before its start. Notes
-- are left out, because they can be long.
SELECT id, area_id, title, starts_at, ends_at, start_date, end_date, start_time, end_time, recurrence_rule
FROM calendar_events
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
  AND (recurrence_rule IS NOT NULL
       OR starts_at < sqlc.arg(until)::timestamptz AND ends_at > sqlc.arg(since)::timestamptz
       OR start_date <= sqlc.arg(to_date)::date AND end_date >= sqlc.arg(from_date)::date)
ORDER BY id;

-- name: LookUpEvents :many
SELECT id, title, starts_at, start_date, archived_at FROM calendar_events
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);
