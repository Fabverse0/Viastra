-- name: ListActiveSessions :many
-- For other modules that hold session IDs, jobs included, so it is not limited to
-- one user. The conditions are those of GetActiveSession.
SELECT sqlc.embed(users), sessions.id AS session_id
FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.id = ANY(sqlc.arg(ids)::uuid[])
  AND sessions.revoked_at IS NULL
  AND sessions.expires_at > now()
  AND users.archived_at IS NULL;
