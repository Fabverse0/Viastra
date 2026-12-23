-- name: HasData :one
SELECT (EXISTS (SELECT 1 FROM goals WHERE goals.user_id = $1) OR
       EXISTS (SELECT 1 FROM milestones WHERE milestones.user_id = $1) OR
       EXISTS (SELECT 1 FROM goal_progress_entries WHERE goal_progress_entries.user_id = $1))::boolean AS has_data;

-- name: RestoreGoals :copyfrom
INSERT INTO goals (
    id, user_id, area_id, title, description, start_date, end_date, status, progress_type,
    manual_progress, completed_at, created_at, updated_at, archived_at, target_value, unit
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16);

-- name: RestoreMilestones :copyfrom
INSERT INTO milestones (
    id, user_id, goal_id, title, due_date, position, celebrate, completed_at, created_at,
    updated_at, archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: RestoreEntries :copyfrom
INSERT INTO goal_progress_entries (
    id, user_id, goal_id, value, note, entry_date, created_at, updated_at, archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
