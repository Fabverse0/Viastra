-- name: ListDevices :many
SELECT * FROM push_subscriptions WHERE user_id = $1 ORDER BY id;

-- name: LockDevices :exec
-- One registration at a time, for all users. So no user exceeds the maximum, and two
-- that swap their browsers cannot block each other.
SELECT pg_advisory_xact_lock(hashtextextended('notifications:devices:' || current_schema(), 0));

-- name: DeleteReplacedDevice :exec
-- The browser got a new endpoint during the same session.
DELETE FROM push_subscriptions
WHERE user_id = $1 AND session_id = $2 AND endpoint <> $3;

-- name: CountOtherDevices :one
SELECT count(*) FROM push_subscriptions WHERE user_id = $1 AND endpoint <> $2;

-- name: SaveDevice :one
-- The endpoint belongs to the browser. When someone else signs in there, the row
-- becomes theirs, under another ID, so that nothing links the two accounts. The keys
-- prove that it is the same browser. Without that proof no row is returned.
INSERT INTO push_subscriptions (user_id, session_id, endpoint, p256dh, auth_secret, browser, platform)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (endpoint) DO UPDATE SET
    id = CASE WHEN push_subscriptions.user_id = excluded.user_id THEN push_subscriptions.id ELSE excluded.id END,
    created_at = CASE WHEN push_subscriptions.user_id = excluded.user_id THEN push_subscriptions.created_at ELSE excluded.created_at END,
    user_id = excluded.user_id,
    session_id = excluded.session_id,
    p256dh = excluded.p256dh,
    auth_secret = excluded.auth_secret,
    browser = excluded.browser,
    platform = excluded.platform,
    failure = NULL,
    failed_at = NULL,
    updated_at = excluded.updated_at
WHERE push_subscriptions.user_id = excluded.user_id
   OR (push_subscriptions.p256dh = excluded.p256dh AND push_subscriptions.auth_secret = excluded.auth_secret)
RETURNING *;

-- name: DeleteDevice :execrows
DELETE FROM push_subscriptions WHERE user_id = $1 AND id = $2;

-- name: MarkDeviceFailed :exec
UPDATE push_subscriptions SET failure = sqlc.arg(failure)::text, failed_at = sqlc.arg(at)::timestamptz
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id);

-- name: ClearDeviceFailure :exec
UPDATE push_subscriptions SET failure = NULL, failed_at = NULL
WHERE user_id = $1 AND id = $2;

-- name: DeleteEndedDevices :exec
-- For devices of any user. By session, because the same browser may have
-- registered again since the caller looked.
DELETE FROM push_subscriptions WHERE session_id = ANY(sqlc.arg(session_ids)::uuid[]);
