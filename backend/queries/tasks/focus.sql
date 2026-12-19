-- name: ListFocusTasks :many
SELECT t.*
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
