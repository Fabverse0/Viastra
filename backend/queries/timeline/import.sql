-- name: HasData :one
SELECT EXISTS (SELECT 1 FROM timeline_events WHERE user_id = $1);

-- name: RestoreEvents :copyfrom
-- The numbers in event_order follow the order of the rows.
INSERT INTO timeline_events (
    id, user_id, occurred_at, event_type, source, entity_type, entity_id, entity_date, payload,
    created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
