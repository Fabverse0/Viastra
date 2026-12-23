-- name: ListDevices :many
SELECT * FROM push_subscriptions WHERE user_id = $1 ORDER BY id;

-- name: LockDevices :exec
-- Registrations of one user wait for each other, so that none exceeds the maximum.
SELECT pg_advisory_xact_lock(hashtextextended('notifications:devices:' || sqlc.arg(user_id)::uuid::text, 0));

-- name: DeleteReplacedDevice :exec
-- The browser got a new endpoint during the same session.
DELETE FROM push_subscriptions
WHERE user_id = $1 AND session_id = $2 AND endpoint <> $3;

-- name: CountOtherDevices :one
SELECT count(*) FROM push_subscriptions WHERE user_id = $1 AND endpoint <> $2;

-- name: SaveDevice :one
-- The endpoint belongs to the browser. When someone else signs in there, the row
-- becomes theirs, under another ID, so that nothing links the two accounts.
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
    rejected_at = NULL,
    updated_at = excluded.updated_at
RETURNING *;

-- name: DeleteDevice :execrows
DELETE FROM push_subscriptions WHERE user_id = $1 AND id = $2;

-- name: MarkDeviceRejected :execrows
-- Changes a row only the first time, so that the refusal is reported once.
UPDATE push_subscriptions SET rejected_at = statement_timestamp()
WHERE user_id = $1 AND id = $2 AND rejected_at IS NULL;

-- name: ClearDeviceRejected :exec
UPDATE push_subscriptions SET rejected_at = NULL
WHERE user_id = $1 AND id = $2 AND rejected_at IS NOT NULL;

-- name: DeleteEndedDevices :exec
-- For devices of any user. By session, because the same browser may have
-- registered again since the caller looked.
DELETE FROM push_subscriptions WHERE session_id = ANY(sqlc.arg(session_ids)::uuid[]);
