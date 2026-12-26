-- name: ListCalendarTasks :many
-- What may be on these days: due or planned one-off tasks, every recurring task, and
-- what else has an occurrence that was done then. A plan of the day before can run into
-- the first day. Notes are left out, because they can be long.
SELECT t.id, t.area_id, t.milestone_id, t.title, t.due_date, t.recurrence_rule, t.recurrence_start,
       t.completed_at, t.archived_at, t.planned_date, t.planned_start, t.planned_end
FROM tasks t
WHERE t.user_id = sqlc.arg(user_id)
  AND (
    (t.archived_at IS NULL AND (
      t.recurrence_rule IS NOT NULL
      OR t.due_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
      OR t.planned_date BETWEEN sqlc.arg(from_date)::date - 1 AND sqlc.arg(to_date)::date
    ))
    OR EXISTS (
      SELECT 1 FROM task_occurrences o
      WHERE o.user_id = t.user_id AND o.task_id = t.id AND o.status = 'done'
        AND COALESCE(o.planned_date, o.occurrence_date) BETWEEN sqlc.arg(from_date)::date - 1 AND sqlc.arg(to_date)::date
    )
  )
ORDER BY t.id;
