-- name: ListDueConnections :many
-- For the jobs, so it covers every user. The longest waiting come first. A refused
-- token is tried again when its time comes, an unreadable one cannot be.
SELECT user_id FROM integrations
WHERE provider = sqlc.arg(provider)
  AND disconnected_at IS NULL
  AND unreadable_since IS NULL
  AND next_sync_at <= sqlc.arg(now)
ORDER BY next_sync_at, id
LIMIT sqlc.arg(max_rows);

-- name: HoldConnection :one
-- Keeps the user from disconnecting or connecting again until the transaction ends.
SELECT EXISTS (
    SELECT 1 FROM integrations
    WHERE user_id = $1 AND provider = $2 AND token_version = $3 AND disconnected_at IS NULL
    FOR SHARE
);

-- name: SetSyncMarker :exec
UPDATE integrations SET sync_marker = $4
WHERE user_id = $1 AND provider = $2 AND token_version = $3 AND disconnected_at IS NULL;

-- name: FinishSync :exec
UPDATE integrations
SET synced_at = sqlc.arg(synced_at),
    next_sync_at = sqlc.arg(next_sync_at),
    account_name = COALESCE(sqlc.narg(account_name), account_name),
    refused_at = NULL,
    refused_reason = NULL
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version) AND disconnected_at IS NULL;

-- name: PostponeSync :exec
UPDATE integrations SET next_sync_at = sqlc.arg(next_sync_at)
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version) AND disconnected_at IS NULL;

-- name: RefuseSync :exec
-- Keeps the time of the first refusal.
UPDATE integrations
SET refused_at = COALESCE(refused_at, statement_timestamp()),
    refused_reason = sqlc.arg(reason)::text,
    next_sync_at = sqlc.arg(next_sync_at)
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version) AND disconnected_at IS NULL;
