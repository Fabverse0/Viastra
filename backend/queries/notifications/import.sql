-- name: DeleteSettings :exec
DELETE FROM notification_settings WHERE user_id = $1;

-- name: RestoreSettings :exec
INSERT INTO notification_settings (
    user_id, quiet_start, quiet_end, check_in_time, morning_summary_time, telegram_enabled, web_push_enabled,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
