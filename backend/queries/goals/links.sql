-- name: LookUpMilestones :many
-- A milestone is out of sight with its goal, even when it is not archived itself.
SELECT m.id, m.goal_id, m.title, (m.archived_at IS NOT NULL OR g.archived_at IS NOT NULL)::boolean AS archived
FROM milestones m
JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
WHERE m.user_id = sqlc.arg(user_id) AND m.id = ANY(sqlc.arg(ids)::uuid[]);
