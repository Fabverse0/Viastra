-- name: AppendDaily :batchexec
-- Adds the state of a day only if the latest event about it says something else, so
-- repeating a job adds nothing. A day that was never recorded needs no clearing.
INSERT INTO timeline_events (user_id, occurred_at, event_type, source, entity_type, entity_id, entity_date, payload)
SELECT sqlc.arg(user_id), COALESCE(sqlc.narg(occurred_at)::timestamptz, clock_timestamp()),
       sqlc.arg(event_type), sqlc.arg(source), sqlc.arg(entity_type), sqlc.arg(entity_id), sqlc.arg(entity_date), sqlc.arg(payload)
FROM (SELECT 1) AS once
LEFT JOIN LATERAL (
    SELECT event.event_type, event.occurred_at, event.payload FROM timeline_events AS event
    WHERE event.user_id = sqlc.arg(user_id)
      AND event.entity_type = sqlc.arg(entity_type) AND event.entity_id = sqlc.arg(entity_id)
      AND COALESCE(event.entity_date, '-infinity'::date) = sqlc.arg(entity_date)::date
      AND event.event_type IN ('commits.recorded', 'commits.cleared', 'coding.recorded', 'coding.cleared')
    ORDER BY event.event_order DESC
    LIMIT 1
) AS latest ON true
WHERE CASE WHEN sqlc.narg(occurred_at)::timestamptz IS NULL
           THEN latest.event_type IS NOT NULL AND latest.event_type <> sqlc.arg(event_type)::text
           ELSE (latest.event_type, latest.occurred_at, latest.payload)
                IS DISTINCT FROM (sqlc.arg(event_type)::text, sqlc.narg(occurred_at)::timestamptz, sqlc.arg(payload)::jsonb)
      END;
