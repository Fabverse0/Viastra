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
-- Keeps the user from disconnecting or connecting again until the transaction ends. Not
-- a shared lock, because two syncs would hold it and then both wait to change the row.
SELECT EXISTS (
    SELECT 1 FROM integrations
    WHERE user_id = $1 AND provider = $2 AND token_version = $3 AND disconnected_at IS NULL
    FOR NO KEY UPDATE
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
    refused_reason = NULL,
    limited_since = NULL
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version) AND disconnected_at IS NULL;

-- name: PostponeSync :exec
UPDATE integrations SET next_sync_at = sqlc.arg(next_sync_at)
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version) AND disconnected_at IS NULL;

-- name: RefuseSync :exec
-- Keeps the time of the first refusal. With synced_at everything else was fetched.
UPDATE integrations
SET refused_at = COALESCE(refused_at, statement_timestamp()),
    refused_reason = sqlc.arg(reason)::text,
    limited_since = NULL,
    synced_at = COALESCE(sqlc.narg(synced_at), synced_at),
    account_name = COALESCE(sqlc.narg(account_name), account_name),
    next_sync_at = sqlc.arg(next_sync_at)
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version) AND disconnected_at IS NULL;

-- name: LimitSync :one
-- A limit that lasts is a refusal that the user should see.
UPDATE integrations
SET limited_since = COALESCE(limited_since, sqlc.arg(now)),
    refused_at = CASE WHEN limited_since <= sqlc.arg(lasting) THEN COALESCE(refused_at, statement_timestamp()) ELSE refused_at END,
    refused_reason = CASE WHEN limited_since <= sqlc.arg(lasting) THEN COALESCE(refused_reason, 'service_blocked') ELSE refused_reason END,
    next_sync_at = sqlc.arg(next_sync_at)
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND token_version = sqlc.arg(token_version) AND disconnected_at IS NULL
RETURNING limited_since;

-- name: RetryRefused :exec
-- The user changed something that may repair a missing permission.
UPDATE integrations SET next_sync_at = LEAST(next_sync_at, sqlc.arg(now))
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND refused_reason = 'missing_permission' AND disconnected_at IS NULL;

-- name: LimitedUntil :one
-- When the service may be asked again, only while it limits the requests.
SELECT next_sync_at FROM integrations
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND limited_since IS NOT NULL AND next_sync_at > sqlc.arg(now);

-- name: MakeDue :exec
-- The user changed what is sent. A limit of the service still holds.
UPDATE integrations SET next_sync_at = LEAST(next_sync_at, sqlc.arg(now))
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider)
  AND limited_since IS NULL AND disconnected_at IS NULL;
