-- name: LookUpTasks :many
SELECT id, title, (archived_at IS NOT NULL)::boolean AS archived
FROM tasks
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);
