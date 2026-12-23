-- name: ListPushRecipients :many
-- For the job, so it goes over every user, one page at a time.
SELECT notification_settings.* FROM notification_settings
WHERE notification_settings.web_push_enabled
  AND notification_settings.user_id > sqlc.arg(after_id)
  AND EXISTS (
      SELECT 1 FROM push_subscriptions
      WHERE push_subscriptions.user_id = notification_settings.user_id
        AND (push_subscriptions.failure IS NULL
            OR (push_subscriptions.failure = 'rejected' AND push_subscriptions.failed_at <= sqlc.arg(rejected_before)))
  )
ORDER BY notification_settings.user_id
LIMIT sqlc.arg(max_rows);

-- name: ListRecipientDevices :many
-- For the job: the devices of one page of users that something can be sent to.
SELECT * FROM push_subscriptions
WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[])
  AND (failure IS NULL OR (failure = 'rejected' AND failed_at <= sqlc.arg(rejected_before)))
ORDER BY id;

-- name: ListDeliveries :many
-- For the job: what one page of users already got, or has being sent.
SELECT user_id, day, kind FROM notification_deliveries
WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[]) AND channel = sqlc.arg(channel) AND day >= sqlc.arg(since);

-- name: ClaimDelivery :one
-- Returns no row when someone else was first.
INSERT INTO notification_deliveries (user_id, day, kind, channel)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, day, kind, channel) DO NOTHING
RETURNING id;

-- name: FinishDelivery :exec
UPDATE notification_deliveries
SET outcome = sqlc.arg(outcome)::text, finished_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id);

-- name: ReleaseDelivery :exec
-- Nothing was sent, so the next run may try again.
DELETE FROM notification_deliveries WHERE user_id = $1 AND id = $2;
