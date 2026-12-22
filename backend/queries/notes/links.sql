-- name: LookUpNotes :many
SELECT id, title, (archived_at IS NOT NULL)::boolean AS archived
FROM notes
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);
