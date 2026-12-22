-- name: ExportEvents :many
-- One page of every stored event, also those the timeline no longer shows. The
-- arguments are the last row of the previous page, or null.
SELECT * FROM timeline_events
WHERE user_id = sqlc.arg(user_id)
  AND (occurred_at, event_order) > (
    COALESCE(sqlc.narg(after_occurred_at)::timestamptz, '-infinity'),
    COALESCE(sqlc.narg(after_event_order)::bigint, 0)
  )
ORDER BY occurred_at, event_order
LIMIT sqlc.arg(max_rows);
