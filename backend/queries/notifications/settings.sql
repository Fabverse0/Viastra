-- name: GetSettings :one
SELECT * FROM notification_settings WHERE user_id = $1;

-- One statement, so that concurrent edits of different fields both survive:
-- a conflicting insert waits for the other and then updates its committed row.
-- name: UpsertSettings :one
INSERT INTO notification_settings (
    user_id, quiet_start, quiet_end, check_in_time, morning_summary_time,
    telegram_enabled, web_push_enabled
)
VALUES (
    sqlc.arg(user_id), sqlc.narg(quiet_start), sqlc.narg(quiet_end), sqlc.arg(check_in_time),
    sqlc.narg(morning_summary_time), sqlc.arg(telegram_enabled), sqlc.arg(web_push_enabled)
)
ON CONFLICT (user_id) DO UPDATE SET
    quiet_start = CASE WHEN sqlc.arg(set_quiet_hours)::boolean THEN EXCLUDED.quiet_start ELSE notification_settings.quiet_start END,
    quiet_end = CASE WHEN sqlc.arg(set_quiet_hours)::boolean THEN EXCLUDED.quiet_end ELSE notification_settings.quiet_end END,
    check_in_time = CASE WHEN sqlc.arg(set_check_in_time)::boolean THEN EXCLUDED.check_in_time ELSE notification_settings.check_in_time END,
    morning_summary_time = CASE WHEN sqlc.arg(set_morning_summary_time)::boolean THEN EXCLUDED.morning_summary_time ELSE notification_settings.morning_summary_time END,
    telegram_enabled = CASE WHEN sqlc.arg(set_telegram_enabled)::boolean THEN EXCLUDED.telegram_enabled ELSE notification_settings.telegram_enabled END,
    web_push_enabled = CASE WHEN sqlc.arg(set_web_push_enabled)::boolean THEN EXCLUDED.web_push_enabled ELSE notification_settings.web_push_enabled END,
    updated_at = statement_timestamp()
RETURNING *;
