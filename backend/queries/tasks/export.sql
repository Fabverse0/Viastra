-- name: ExportTasks :many
-- One page of one list. after_id is the last row of the previous page, or null.
SELECT id, user_id, area_id, milestone_id, title, notes, due_date,
       recurrence_rule, recurrence_start, completed_at, created_at, updated_at, archived_at,
       planned_date, planned_start, planned_end
FROM tasks
WHERE user_id = sqlc.arg(user_id)
  AND CASE WHEN archived_at IS NOT NULL THEN 'archived'
           WHEN recurrence_rule IS NOT NULL THEN 'recurring'
           WHEN completed_at IS NOT NULL THEN 'completed'
           ELSE 'open' END = sqlc.arg(list)::text
  AND id > COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportOccurrences :many
SELECT * FROM task_occurrences WHERE user_id = $1 ORDER BY task_id, occurrence_date;

-- name: ExportFocus :many
SELECT * FROM daily_focus WHERE user_id = $1 ORDER BY focus_date, position;
