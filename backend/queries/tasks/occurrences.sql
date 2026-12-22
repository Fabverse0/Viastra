-- name: GetOccurrence :one
SELECT * FROM task_occurrences WHERE user_id = $1 AND task_id = $2 AND occurrence_date = $3;

-- name: ListDayOccurrences :many
SELECT * FROM task_occurrences WHERE user_id = $1 AND occurrence_date = $2;

-- name: UpsertOccurrence :one
INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, completed_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (task_id, occurrence_date) DO UPDATE
SET status = EXCLUDED.status,
    completed_at = CASE WHEN EXCLUDED.status = 'done'
                        THEN COALESCE(task_occurrences.completed_at, EXCLUDED.completed_at) END,
    updated_at = statement_timestamp()
WHERE task_occurrences.user_id = EXCLUDED.user_id
RETURNING *;

-- name: ListOccurrencesBetween :many
SELECT task_id, occurrence_date, status
FROM task_occurrences
WHERE user_id = sqlc.arg(user_id)
  AND occurrence_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date);
