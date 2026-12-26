-- name: ListEventsAmong :many
-- ListEvents for some of the event types and items.
WITH visible_events AS NOT MATERIALIZED (
    SELECT event.event_order, event.id, event.occurred_at, event.event_type, event.entity_type, event.entity_id, event.entity_date, event.payload
    FROM timeline_events AS event
    WHERE event.user_id = sqlc.arg(user_id)
      AND event.event_type = ANY(sqlc.arg(event_types)::text[]) AND event.entity_id = ANY(sqlc.arg(entity_ids)::uuid[])
      AND event.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND event.occurred_at < sqlc.arg(until_at)::timestamptz
      AND (
        event.event_type IN ('note.created', 'achievement.created')
        OR NOT EXISTS (
            SELECT 1 FROM timeline_events AS newer
            WHERE newer.user_id = event.user_id
              AND newer.entity_type = event.entity_type AND newer.entity_id = event.entity_id
              AND COALESCE(newer.entity_date, '-infinity'::date) = COALESCE(event.entity_date, '-infinity'::date)
              AND newer.event_order > event.event_order
              AND newer.event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                                       'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared',
                                       'wishlist.fulfilled', 'wishlist.unfulfilled')
        )
      )
)
SELECT event.id, event.occurred_at, event.event_type, event.entity_type, event.entity_id, event.entity_date, event.payload
FROM visible_events AS event
WHERE (event.occurred_at, event.event_order) < (
    sqlc.arg(before_at)::timestamptz,
    COALESCE((
        SELECT marker.event_order FROM visible_events AS marker
        WHERE marker.id = sqlc.arg(before_id)::uuid AND marker.occurred_at = sqlc.arg(before_at)
    ), 0::bigint)
)
ORDER BY event.occurred_at DESC, event.event_order DESC
LIMIT sqlc.arg(max_rows);

-- name: CountEventsAmong :many
SELECT event.event_type, count(*) AS total
FROM timeline_events AS event
WHERE event.user_id = sqlc.arg(user_id)
  AND event.event_type = ANY(sqlc.arg(event_types)::text[]) AND event.entity_id = ANY(sqlc.arg(entity_ids)::uuid[])
  AND event.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND event.occurred_at < sqlc.arg(until_at)::timestamptz
  AND (
    event.event_type IN ('note.created', 'achievement.created')
    OR NOT EXISTS (
        SELECT 1 FROM timeline_events AS newer
        WHERE newer.user_id = event.user_id
          AND newer.entity_type = event.entity_type AND newer.entity_id = event.entity_id
          AND COALESCE(newer.entity_date, '-infinity'::date) = COALESCE(event.entity_date, '-infinity'::date)
          AND newer.event_order > event.event_order
          AND newer.event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                                   'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared',
                                   'wishlist.fulfilled', 'wishlist.unfulfilled')
    )
  )
GROUP BY event.event_type;
