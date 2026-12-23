-- name: ListIntegrations :many
-- Without the tokens, so that they cannot end up in a response.
SELECT provider, scopes, connected_at, disconnected_at FROM integrations
WHERE user_id = $1
ORDER BY provider;

-- name: Connect :exec
-- Connecting again replaces everything the previous connection left.
INSERT INTO integrations (user_id, provider, scopes, access_token, refresh_token, access_token_expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, provider) DO UPDATE SET
    scopes = excluded.scopes,
    access_token = excluded.access_token,
    refresh_token = excluded.refresh_token,
    access_token_expires_at = excluded.access_token_expires_at,
    connected_at = excluded.connected_at,
    disconnected_at = NULL;

-- name: GetConnection :one
SELECT * FROM integrations
WHERE user_id = $1 AND provider = $2 AND disconnected_at IS NULL;

-- name: UpdateTokens :execrows
-- Refreshing a token takes a while. If the user disconnected or connected again
-- meanwhile, connected_at or disconnected_at no longer matches and nothing changes.
UPDATE integrations
SET access_token = sqlc.arg(access_token),
    refresh_token = sqlc.arg(refresh_token),
    access_token_expires_at = sqlc.arg(access_token_expires_at)
WHERE user_id = sqlc.arg(user_id)
  AND provider = sqlc.arg(provider)
  AND connected_at = sqlc.arg(connected_at)
  AND disconnected_at IS NULL;

-- name: Disconnect :execrows
-- Disconnecting twice keeps the first time.
UPDATE integrations
SET scopes = '{}',
    access_token = NULL,
    refresh_token = NULL,
    access_token_expires_at = NULL,
    disconnected_at = COALESCE(disconnected_at, statement_timestamp())
WHERE user_id = $1 AND provider = $2;

-- name: ListOutdatedTokens :many
-- For the job that finishes a key change, so it covers every user.
SELECT * FROM integrations
WHERE id > sqlc.arg(after_id)
  AND (substring(access_token FROM 1 FOR octet_length(sqlc.arg(current_header)::bytea)) <> sqlc.arg(current_header)::bytea
    OR substring(refresh_token FROM 1 FOR octet_length(sqlc.arg(current_header)::bytea)) <> sqlc.arg(current_header)::bytea)
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ReplaceTokens :exec
-- Changes nothing when the tokens were changed since they were read.
UPDATE integrations
SET access_token = sqlc.arg(access_token),
    refresh_token = sqlc.arg(refresh_token)
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND access_token = sqlc.arg(old_access_token)
  AND refresh_token IS NOT DISTINCT FROM sqlc.narg(old_refresh_token);
