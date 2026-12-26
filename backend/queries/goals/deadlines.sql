-- name: ListDeadlines :many
-- A goal that was given up has no deadline any more, and neither have its milestones.
SELECT g.id, g.id AS goal_id, false AS is_milestone, g.title, g.area_id, g.end_date AS due_date,
       (g.status = 'completed')::boolean AS done
FROM goals g
WHERE g.user_id = sqlc.arg(user_id) AND g.archived_at IS NULL AND g.status <> 'cancelled'
  AND g.end_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
UNION ALL
SELECT m.id, m.goal_id, true, m.title, g.area_id, m.due_date, (m.completed_at IS NOT NULL)::boolean
FROM milestones m
JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
WHERE m.user_id = sqlc.arg(user_id) AND m.archived_at IS NULL AND g.archived_at IS NULL AND g.status <> 'cancelled'
  AND m.due_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY due_date, is_milestone, id;

-- name: ListMilestoneAreas :many
SELECT m.id, g.area_id
FROM milestones m
JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
WHERE m.user_id = sqlc.arg(user_id) AND m.id = ANY(sqlc.arg(ids)::uuid[]);
