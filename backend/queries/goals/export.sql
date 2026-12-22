-- name: ExportGoals :many
SELECT * FROM goals WHERE user_id = $1 ORDER BY id;

-- name: ExportMilestones :many
SELECT * FROM milestones WHERE user_id = $1
ORDER BY goal_id, (archived_at IS NOT NULL), position, id;

-- name: ExportEntries :many
-- One page. The arguments are the last row of the previous page, or null.
SELECT * FROM goal_progress_entries
WHERE user_id = sqlc.arg(user_id)
  AND (goal_id, entry_date, id) > (
    COALESCE(sqlc.narg(after_goal_id)::uuid, '00000000-0000-0000-0000-000000000000'),
    COALESCE(sqlc.narg(after_date)::date, '-infinity'),
    COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
  )
ORDER BY goal_id, entry_date, id
LIMIT sqlc.arg(max_rows);
