-- name: HasData :one
SELECT (EXISTS (SELECT 1 FROM tasks WHERE tasks.user_id = $1) OR
       EXISTS (SELECT 1 FROM task_occurrences WHERE task_occurrences.user_id = $1) OR
       EXISTS (SELECT 1 FROM daily_focus WHERE daily_focus.user_id = $1))::boolean AS has_data;

-- name: RestoreTasks :copyfrom
INSERT INTO tasks (
    id, user_id, area_id, milestone_id, title, notes, due_date, recurrence_rule, recurrence_start,
    completed_at, created_at, updated_at, archived_at, planned_date, planned_start, planned_end
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16);

-- name: RestoreOccurrences :copyfrom
INSERT INTO task_occurrences (
    task_id, user_id, occurrence_date, status, completed_at, created_at, updated_at, planned_date, planned_start, planned_end
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: RestoreFocus :copyfrom
INSERT INTO daily_focus (
    user_id, focus_date, position, task_id, created_at
) VALUES ($1, $2, $3, $4, $5);
