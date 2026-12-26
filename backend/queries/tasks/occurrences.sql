-- name: GetOccurrence :one
SELECT * FROM task_occurrences WHERE user_id = $1 AND task_id = $2 AND occurrence_date = $3;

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

-- name: ListOccurrences :many
-- The occurrences that are on one of these days now, or were before they were moved.
SELECT * FROM task_occurrences
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(task_id)::uuid IS NULL OR task_id = sqlc.narg(task_id))
  AND (occurrence_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
       OR planned_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date))
ORDER BY task_id, occurrence_date;

-- name: PlanOccurrence :one
-- Null dates and times put the occurrence back.
INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, planned_date, planned_start, planned_end)
VALUES ($1, $2, $3, 'open', $4, $5, $6)
ON CONFLICT (task_id, occurrence_date) DO UPDATE
SET planned_date = EXCLUDED.planned_date, planned_start = EXCLUDED.planned_start, planned_end = EXCLUDED.planned_end,
    updated_at = statement_timestamp()
WHERE task_occurrences.user_id = EXCLUDED.user_id
RETURNING *;

-- name: ListUndonePlans :many
SELECT * FROM task_occurrences
WHERE user_id = $1 AND task_id = $2 AND planned_date IS NOT NULL AND status <> 'done'
ORDER BY occurrence_date;

-- name: ListMoves :many
-- The days that a task's occurrences left for another one.
SELECT occurrence_date FROM task_occurrences
WHERE user_id = $1 AND task_id = $2 AND planned_date <> occurrence_date;

-- name: ClearPlans :exec
UPDATE task_occurrences
SET planned_date = NULL, planned_start = NULL, planned_end = NULL, updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND task_id = sqlc.arg(task_id)
  AND occurrence_date = ANY(sqlc.arg(dates)::date[]);
