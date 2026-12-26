-- name: ListFocusTasks :many
SELECT t.id, t.user_id, t.area_id, t.milestone_id, t.title, t.notes, t.due_date,
       t.recurrence_rule, t.recurrence_start, t.completed_at, t.created_at, t.updated_at, t.archived_at,
       t.planned_date, t.planned_start, t.planned_end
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

-- name: CountFocusDays :many
-- Done as in the day view: the task is completed, or an occurrence on that day is done.
SELECT f.focus_date,
       count(*) AS total,
       count(*) FILTER (WHERE t.completed_at IS NOT NULL OR EXISTS (
           SELECT 1 FROM task_occurrences o
           WHERE o.user_id = f.user_id AND o.task_id = f.task_id AND o.status = 'done'
             AND COALESCE(o.planned_date, o.occurrence_date) = f.focus_date
       )) AS done
FROM daily_focus f
JOIN tasks t ON t.id = f.task_id AND t.user_id = f.user_id
WHERE f.user_id = sqlc.arg(user_id)
  AND f.focus_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
  AND t.archived_at IS NULL
GROUP BY f.focus_date
ORDER BY f.focus_date;
