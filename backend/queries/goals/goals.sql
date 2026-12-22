-- name: HasOpenGoals :one
SELECT EXISTS (
    SELECT 1 FROM goals
    WHERE user_id = $1 AND area_id = $2
      AND archived_at IS NULL AND status IN ('active', 'paused')
);

-- name: ListGoals :many
SELECT * FROM goals
WHERE user_id = sqlc.arg(user_id)
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (sqlc.narg(area_id)::uuid IS NULL OR area_id = sqlc.narg(area_id))
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
ORDER BY created_at DESC, id DESC;

-- name: GetGoal :one
SELECT * FROM goals WHERE user_id = $1 AND id = $2;

-- name: ListGoalReferences :many
SELECT id, title, status, archived_at FROM goals
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListOpenGoals :many
SELECT * FROM goals
WHERE user_id = $1 AND archived_at IS NULL AND status IN ('active', 'paused')
  AND area_id = ANY(sqlc.arg(area_ids)::uuid[])
ORDER BY created_at DESC, id DESC;

-- name: GoalTitleExists :one
-- Archived goals count too, so importing again never brings back a copy.
SELECT EXISTS (
    SELECT 1 FROM goals
    WHERE user_id = sqlc.arg(user_id) AND area_id = sqlc.arg(area_id)
      AND lower(title) = lower(sqlc.arg(title)::text)
      AND start_date BETWEEN sqlc.arg(period_start)::date AND sqlc.arg(period_end)::date
);

-- name: CreateGoal :one
INSERT INTO goals (user_id, area_id, title, description, start_date, end_date, progress_type, manual_progress, target_value, unit)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: UpdateGoal :one
UPDATE goals
SET area_id = sqlc.arg(area_id), title = sqlc.arg(title), description = sqlc.arg(description),
    start_date = sqlc.arg(start_date), end_date = sqlc.arg(end_date), status = sqlc.arg(status),
    progress_type = sqlc.arg(progress_type), manual_progress = sqlc.arg(manual_progress),
    target_value = sqlc.narg(target_value), unit = sqlc.arg(unit),
    completed_at = CASE WHEN sqlc.arg(status) = 'completed'
                        THEN COALESCE(completed_at, statement_timestamp()) END,
    archived_at = CASE WHEN sqlc.arg(archived)::boolean
                       THEN COALESCE(archived_at, statement_timestamp()) END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;
