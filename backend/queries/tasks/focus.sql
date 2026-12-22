-- name: ListFocusTasks :many
SELECT t.id, t.user_id, t.area_id, t.milestone_id, t.title, t.notes, t.due_date,
       t.recurrence_rule, t.recurrence_start, t.completed_at, t.created_at, t.updated_at, t.archived_at
FROM daily_focus f
JOIN tasks t ON t.id = f.task_id AND t.user_id = f.user_id
WHERE f.user_id = $1 AND f.focus_date = $2 AND t.archived_at IS NULL
ORDER BY f.position;

-- name: ClearFocus :exec
DELETE FROM daily_focus WHERE user_id = $1 AND focus_date = $2;

-- name: InsertFocus :exec
INSERT INTO daily_focus (user_id, focus_date, position, task_id)
SELECT sqlc.arg(user_id), sqlc.arg(focus_date), position, task_id
FROM unnest(sqlc.arg(task_ids)::uuid[]) WITH ORDINALITY AS ordered(task_id, position);
