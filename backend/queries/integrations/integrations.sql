-- name: ListIntegrations :many
-- Without the tokens, so that they cannot end up in a response.
SELECT provider, scopes, account_name, connected_at, disconnected_at, unreadable_since, refused_reason, synced_at
FROM integrations
WHERE user_id = $1
ORDER BY provider;

-- name: Connect :exec
-- Connecting again replaces everything the previous connection left.
INSERT INTO integrations (user_id, provider, scopes, account_name, access_token, refresh_token, access_token_expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (user_id, provider) DO UPDATE SET
    scopes = excluded.scopes,
    account_name = excluded.account_name,
    access_token = excluded.access_token,
    refresh_token = excluded.refresh_token,
    access_token_expires_at = excluded.access_token_expires_at,
    token_version = integrations.token_version + 1,
    connected_at = excluded.connected_at,
    disconnected_at = NULL,
    unreadable_since = NULL,
    refused_at = NULL,
    refused_reason = NULL,
    limited_since = NULL,
    synced_at = NULL,
    next_sync_at = excluded.next_sync_at,
    sync_marker = NULL;

-- name: GetConnection :one
SELECT * FROM integrations
WHERE user_id = $1 AND provider = $2 AND disconnected_at IS NULL;

-- name: UpdateTokens :execrows
-- Refreshing a token takes a while. If the tokens were refreshed, replaced or
-- removed meanwhile, the version no longer matches and nothing changes. Without a
-- new refresh token the stored one stays, possibly still under an older key.
UPDATE integrations
SET access_token = sqlc.arg(access_token),
    refresh_token = COALESCE(sqlc.narg(refresh_token), refresh_token),
    access_token_expires_at = sqlc.arg(access_token_expires_at),
    token_version = token_version + 1
WHERE user_id = sqlc.arg(user_id)
  AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version);

-- name: Disconnect :execrows
-- Disconnecting twice keeps the first time.
UPDATE integrations
SET scopes = '{}',
    account_name = NULL,
    access_token = NULL,
    refresh_token = NULL,
    access_token_expires_at = NULL,
    token_version = token_version + 1,
    unreadable_since = NULL,
    refused_at = NULL,
    refused_reason = NULL,
    limited_since = NULL,
    sync_marker = NULL,
    disconnected_at = COALESCE(disconnected_at, statement_timestamp())
WHERE user_id = $1 AND provider = $2;

-- name: ListOutdatedTokens :many
-- For the job that finishes a key change, so it covers every user. The two tokens
-- of a row can be under different keys. Unreadable rows are always tried again.
SELECT * FROM integrations
WHERE id > sqlc.arg(after_id)
  AND (substring(access_token FROM 1 FOR octet_length(sqlc.arg(current_header)::bytea)) <> sqlc.arg(current_header)::bytea
    OR substring(refresh_token FROM 1 FOR octet_length(sqlc.arg(current_header)::bytea)) <> sqlc.arg(current_header)::bytea
    OR unreadable_since IS NOT NULL)
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ReplaceTokens :exec
-- The same tokens under another key, so the version stays and a refresh that is
-- under way still succeeds. Changes nothing when newer tokens arrived meanwhile.
UPDATE integrations
SET access_token = sqlc.arg(access_token),
    refresh_token = sqlc.arg(refresh_token),
    unreadable_since = NULL
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND token_version = sqlc.arg(token_version);

-- name: MarkUnreadable :execrows
-- Reports a row only the first time.
UPDATE integrations
SET unreadable_since = statement_timestamp()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND token_version = sqlc.arg(token_version)
  AND unreadable_since IS NULL;
