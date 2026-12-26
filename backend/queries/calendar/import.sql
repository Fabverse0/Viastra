-- name: HasData :one
SELECT (EXISTS (SELECT 1 FROM calendar_events WHERE calendar_events.user_id = $1) OR
       EXISTS (SELECT 1 FROM calendar_event_occurrences WHERE calendar_event_occurrences.user_id = $1))::boolean AS has_data;

-- name: RestoreEvents :copyfrom
INSERT INTO calendar_events (
    id, user_id, area_id, title, notes, starts_at, ends_at, start_date, end_date,
    created_at, updated_at, archived_at, start_time, end_time, recurrence_rule
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: RestoreChanges :copyfrom
INSERT INTO calendar_event_occurrences (
    event_id, user_id, occurrence_date, cancelled, start_date, end_date, start_time, end_time, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
