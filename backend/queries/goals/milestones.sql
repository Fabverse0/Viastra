-- name: ListMilestones :many
SELECT * FROM milestones WHERE user_id = $1 AND goal_id = $2
ORDER BY (archived_at IS NOT NULL), position, id;

-- name: ListActiveMilestoneCompletion :many
SELECT id, goal_id, completed_at
FROM milestones
WHERE user_id = sqlc.arg(user_id) AND goal_id = ANY(sqlc.arg(goal_ids)::uuid[])
  AND archived_at IS NULL;

-- name: MilestoneLinkArchived :one
SELECT m.archived_at IS NOT NULL OR g.archived_at IS NOT NULL AS archived
FROM milestones m
JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
WHERE m.user_id = $1 AND m.id = $2;

-- name: GetMilestone :one
SELECT * FROM milestones WHERE user_id = $1 AND id = $2;

-- name: NextMilestonePosition :one
SELECT (COALESCE(max(position), 0) + 1)::integer FROM milestones
WHERE user_id = $1 AND goal_id = $2 AND archived_at IS NULL;

-- name: CreateMilestone :one
INSERT INTO milestones (user_id, goal_id, title, due_date, celebrate, position)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateMilestone :one
UPDATE milestones
SET title = sqlc.arg(title), due_date = sqlc.narg(due_date),
    celebrate = sqlc.arg(celebrate), position = sqlc.arg(position),
    completed_at = CASE WHEN sqlc.arg(completed)::boolean
                        THEN COALESCE(completed_at, statement_timestamp()) END,
    archived_at = CASE WHEN sqlc.arg(archived)::boolean
                       THEN COALESCE(archived_at, statement_timestamp()) END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: ReorderMilestones :exec
UPDATE milestones
SET position = array_position(sqlc.arg(ids)::uuid[], id), updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND goal_id = sqlc.arg(goal_id) AND archived_at IS NULL;

-- name: ListAreaMilestoneIDs :many
-- Archived milestones and goals count too: their tasks still belong to the area.
SELECT m.id
FROM milestones m
JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
WHERE m.user_id = sqlc.arg(user_id) AND g.area_id = sqlc.arg(area_id);
