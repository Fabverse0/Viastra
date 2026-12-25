-- name: ListTasks :many
SELECT id, user_id, area_id, milestone_id, title, notes, due_date,
       recurrence_rule, recurrence_start, completed_at, created_at, updated_at, archived_at,
       planned_date, planned_start, planned_end
FROM tasks
WHERE user_id = sqlc.arg(user_id)
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  -- A milestone task has no area of its own: its goal's area decides.
  AND (sqlc.narg(area_id)::uuid IS NULL OR area_id = sqlc.narg(area_id)
       OR milestone_id = ANY(sqlc.arg(area_milestone_ids)::uuid[]))
  AND (sqlc.narg(milestone_id)::uuid IS NULL OR milestone_id = sqlc.narg(milestone_id))
  AND (sqlc.narg(completed)::boolean IS NULL OR (completed_at IS NOT NULL) = sqlc.narg(completed))
  -- A plan for a day that is over no longer schedules an open task.
  AND (sqlc.narg(unscheduled_on)::date IS NULL
       OR (recurrence_rule IS NULL AND completed_at IS NULL
           AND (planned_date IS NULL OR planned_date < sqlc.narg(unscheduled_on))))
  AND (updated_at, id) < (sqlc.arg(after_updated_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: GetTask :one
SELECT id, user_id, area_id, milestone_id, title, notes, due_date,
       recurrence_rule, recurrence_start, completed_at, created_at, updated_at, archived_at,
       planned_date, planned_start, planned_end
FROM tasks WHERE user_id = $1 AND id = $2;

-- name: CreateTask :one
INSERT INTO tasks (user_id, area_id, milestone_id, title, notes, due_date, recurrence_rule, recurrence_start, completed_at,
                   planned_date, planned_start, planned_end)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, user_id, area_id, milestone_id, title, notes, due_date,
          recurrence_rule, recurrence_start, completed_at, created_at, updated_at, archived_at,
          planned_date, planned_start, planned_end;

-- name: UpdateTask :one
UPDATE tasks
SET area_id = sqlc.narg(area_id), milestone_id = sqlc.narg(milestone_id),
    title = sqlc.arg(title), notes = sqlc.arg(notes), due_date = sqlc.narg(due_date),
    recurrence_rule = sqlc.narg(recurrence_rule), recurrence_start = sqlc.narg(recurrence_start),
    completed_at = sqlc.narg(completed_at),
    planned_date = sqlc.narg(planned_date), planned_start = sqlc.narg(planned_start), planned_end = sqlc.narg(planned_end),
    archived_at = CASE WHEN sqlc.arg(archived)::boolean
                       THEN COALESCE(archived_at, statement_timestamp()) END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING id, user_id, area_id, milestone_id, title, notes, due_date,
          recurrence_rule, recurrence_start, completed_at, created_at, updated_at, archived_at,
          planned_date, planned_start, planned_end;

-- name: ListDayTasks :many
SELECT t.id, t.user_id, t.area_id, t.milestone_id, t.title, t.notes, t.due_date,
       t.recurrence_rule, t.recurrence_start, t.completed_at, t.created_at, t.updated_at, t.archived_at,
       t.planned_date, t.planned_start, t.planned_end
FROM tasks t
WHERE t.user_id = sqlc.arg(user_id)
  AND (
    (t.archived_at IS NULL AND (
      t.recurrence_rule IS NOT NULL
      OR t.due_date = sqlc.arg(task_date)::date
      OR t.planned_date = sqlc.arg(task_date)
      OR (sqlc.arg(include_overdue)::boolean AND t.due_date < sqlc.arg(task_date) AND t.completed_at IS NULL)
    ))
    OR (t.completed_at >= sqlc.arg(day_start)::timestamptz AND t.completed_at < sqlc.arg(day_end)::timestamptz)
    OR EXISTS (
      SELECT 1 FROM task_occurrences o
      WHERE o.user_id = t.user_id AND o.task_id = t.id
        AND COALESCE(o.planned_date, o.occurrence_date) = sqlc.arg(task_date) AND o.status = 'done'
    )
  )
ORDER BY t.due_date, t.created_at, t.id;

-- name: CountMilestoneTasks :many
-- done and total count one-off tasks. last_done_at also sees done occurrences.
SELECT t.milestone_id,
       count(*) FILTER (WHERE t.recurrence_rule IS NULL AND t.completed_at IS NOT NULL) AS done,
       count(*) FILTER (WHERE t.recurrence_rule IS NULL) AS total,
       max(GREATEST(t.completed_at, (
           SELECT max(o.completed_at) FROM task_occurrences o
           WHERE o.user_id = t.user_id AND o.task_id = t.id AND o.status = 'done'
       )))::timestamptz AS last_done_at
FROM tasks t
WHERE t.user_id = sqlc.arg(user_id)
  AND t.milestone_id = ANY(sqlc.arg(milestone_ids)::uuid[])
  AND t.archived_at IS NULL
GROUP BY t.milestone_id;

-- name: ListConsistencyTasks :many
-- A task whose rule was removed still counts through its done occurrences.
SELECT t.id, t.title, t.recurrence_rule, t.recurrence_start, t.archived_at
FROM tasks t
WHERE t.user_id = sqlc.arg(user_id)
  AND (
    (t.recurrence_rule IS NOT NULL AND (t.archived_at IS NULL OR t.archived_at >= sqlc.arg(window_start)::timestamptz))
    OR EXISTS (
      SELECT 1 FROM task_occurrences o
      WHERE o.user_id = t.user_id AND o.task_id = t.id
        AND COALESCE(o.planned_date, o.occurrence_date) BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date) AND o.status = 'done'
    )
  )
ORDER BY t.created_at, t.id;
