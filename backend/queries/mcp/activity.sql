-- name: AddActivity :exec
INSERT INTO ai_activity (user_id, token_id, tool, kinds, results, outcome)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListActivity :many
SELECT sqlc.embed(a), t.name AS token_name
FROM ai_activity a
JOIN ai_tokens t ON t.id = a.token_id AND t.user_id = a.user_id
WHERE a.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(token_id)::uuid IS NULL OR a.token_id = sqlc.narg(token_id)::uuid)
  AND (sqlc.narg(before_id)::uuid IS NULL OR a.id < sqlc.narg(before_id)::uuid)
ORDER BY a.id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: DeleteOldActivity :execrows
-- Of every user, in small batches, because a job runs it.
DELETE FROM ai_activity
WHERE id IN (
    SELECT id FROM ai_activity
    WHERE created_at < statement_timestamp() - sqlc.arg(days)::integer * interval '24 hours'
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED
);
