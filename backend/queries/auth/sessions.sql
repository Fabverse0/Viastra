-- name: CreateSession :exec
INSERT INTO sessions (user_id, token_hash, expires_at)
VALUES ($1, $2, $3);

-- name: GetActiveSession :one
SELECT sqlc.embed(users), sessions.id AS session_id, sessions.expires_at
FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = $1
  AND sessions.revoked_at IS NULL
  AND sessions.expires_at > now()
  AND users.archived_at IS NULL;

-- name: ExtendSession :exec
UPDATE sessions
SET expires_at = $3
WHERE id = $1
  AND user_id = $2
  AND revoked_at IS NULL;

-- name: RevokeSession :exec
UPDATE sessions
SET revoked_at = now()
WHERE token_hash = $1
  AND revoked_at IS NULL;

-- name: RevokeUserSessions :exec
UPDATE sessions
SET revoked_at = now()
WHERE user_id = $1
  AND revoked_at IS NULL;

-- name: DeleteExpiredSessions :execrows
-- In small batches, so that no sign-in waits for a long delete. A session that is
-- being extended right now is locked, and the next run looks at it again.
DELETE FROM sessions
WHERE id IN (
    SELECT id FROM sessions
    WHERE expires_at <= now()
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED
);
