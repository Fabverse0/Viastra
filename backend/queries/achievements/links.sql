-- name: LookUpAchievements :many
SELECT id, title, (archived_at IS NOT NULL)::boolean AS archived
FROM achievements
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]) AND withdrawn_at IS NULL;
