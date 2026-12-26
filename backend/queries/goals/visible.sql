-- name: ListGoalAreas :many
SELECT id, area_id, title, unit FROM goals WHERE user_id = $1;

-- name: ListMCPMilestoneAreas :many
SELECT m.id, g.area_id, m.title
FROM milestones m
JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
WHERE m.user_id = $1;

-- name: ListGoalsAmong :many
-- A UUIDv7 starts with the time, so the newest goal comes first.
SELECT * FROM goals
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
  AND id = ANY(sqlc.arg(ids)::uuid[])
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::integer;
