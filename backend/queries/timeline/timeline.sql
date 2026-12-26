-- name: AppendEvent :exec
INSERT INTO timeline_events (user_id, event_type, entity_type, entity_id, entity_date, payload)
VALUES (
    sqlc.arg(user_id), sqlc.arg(event_type), sqlc.arg(entity_type), sqlc.arg(entity_id), sqlc.narg(entity_date),
    CASE WHEN sqlc.arg(entity_type)::text = 'daily_log' THEN jsonb_build_object('mood', sqlc.narg(mood)::smallint)
         ELSE jsonb_build_object('title', sqlc.arg(title)::text) END
);

-- name: ListEvents :many
SELECT event.id, event.occurred_at, event.event_type, event.source,
       event.entity_type, event.entity_id, event.entity_date, event.payload
FROM timeline_events AS event
WHERE event.user_id = sqlc.arg(user_id)
  AND event.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND event.occurred_at < sqlc.arg(until_at)::timestamptz
  AND (event.occurred_at, event.event_order) < (
    sqlc.arg(before_at)::timestamptz,
    COALESCE((
        SELECT marker.event_order FROM timeline_events AS marker
        WHERE marker.user_id = sqlc.arg(user_id) AND marker.id = sqlc.arg(before_id)::uuid
          AND marker.occurred_at = sqlc.arg(before_at)
    ), 0::bigint)
  )
  AND event.event_type NOT IN ('task.reopened', 'milestone.reopened', 'goal.reopened', 'mood.cleared', 'wishlist.unfulfilled',
                               'commits.cleared', 'coding.cleared')
  AND (
    event.event_type NOT IN ('task.completed', 'milestone.completed', 'goal.completed', 'mood.recorded', 'wishlist.fulfilled',
                             'commits.recorded', 'coding.recorded')
    OR NOT EXISTS (
        SELECT 1 FROM timeline_events AS newer
        WHERE newer.user_id = event.user_id
          AND newer.entity_type = event.entity_type AND newer.entity_id = event.entity_id
          AND COALESCE(newer.entity_date, '-infinity'::date) = COALESCE(event.entity_date, '-infinity'::date)
          AND newer.event_order > event.event_order
          AND newer.event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                                   'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared',
                                   'wishlist.fulfilled', 'wishlist.unfulfilled',
                                   'commits.recorded', 'commits.cleared', 'coding.recorded', 'coding.cleared')
    )
  )
ORDER BY event.occurred_at DESC, event.event_order DESC
LIMIT sqlc.arg(max_rows);

-- name: SummarizeActivity :one
WITH visible AS (
    SELECT event.event_type, event.entity_id, event.payload, event.occurred_at, event.event_order
    FROM timeline_events AS event
    WHERE event.user_id = sqlc.arg(user_id)
      AND event.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND event.occurred_at < sqlc.arg(until_at)::timestamptz
      AND event.event_type IN ('task.completed', 'milestone.completed', 'goal.completed', 'note.created')
      AND (
        event.event_type = 'note.created' OR NOT EXISTS (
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
SELECT count(*) FILTER (WHERE event_type = 'task.completed') AS tasks_completed,
       count(*) FILTER (WHERE event_type = 'milestone.completed') AS milestones_completed,
       count(*) FILTER (WHERE event_type = 'goal.completed') AS goals_completed,
       count(*) FILTER (WHERE event_type = 'note.created') AS notes_created,
       (SELECT COALESCE(jsonb_agg(jsonb_build_object('id', recent.entity_id, 'title', recent.payload->>'title')
                                 ORDER BY recent.occurred_at DESC, recent.event_order DESC), '[]'::jsonb)
        FROM (
            SELECT entity_id, payload, occurred_at, event_order FROM visible WHERE event_type = 'goal.completed'
            ORDER BY occurred_at DESC, event_order DESC LIMIT sqlc.arg(title_limit)::int
        ) AS recent)::jsonb AS completed_goals,
       (SELECT COALESCE(jsonb_agg(jsonb_build_object('id', recent.entity_id, 'title', recent.payload->>'title')
                                 ORDER BY recent.occurred_at DESC, recent.event_order DESC), '[]'::jsonb)
        FROM (
            SELECT entity_id, payload, occurred_at, event_order FROM visible WHERE event_type = 'milestone.completed'
            ORDER BY occurred_at DESC, event_order DESC LIMIT sqlc.arg(title_limit)::int
        ) AS recent)::jsonb AS completed_milestones
FROM visible;

-- name: CountCompletedTasks :many
-- Completed tasks between each pair of neighbouring boundaries, by the latest
-- state rule of SummarizeActivity. Bucket 1 starts at the first boundary.
SELECT width_bucket(event.occurred_at, sqlc.arg(boundaries)::timestamptz[])::integer AS bucket, count(*) AS total
FROM timeline_events AS event
WHERE event.user_id = sqlc.arg(user_id)
  AND event.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND event.occurred_at < sqlc.arg(until_at)::timestamptz
  AND event.event_type = 'task.completed'
  AND NOT EXISTS (
    SELECT 1 FROM timeline_events AS newer
    WHERE newer.user_id = event.user_id
      AND newer.entity_type = event.entity_type AND newer.entity_id = event.entity_id
      AND COALESCE(newer.entity_date, '-infinity'::date) = COALESCE(event.entity_date, '-infinity'::date)
      AND newer.event_order > event.event_order
      AND newer.event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                               'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared',
                               'wishlist.fulfilled', 'wishlist.unfulfilled')
  )
GROUP BY 1;
