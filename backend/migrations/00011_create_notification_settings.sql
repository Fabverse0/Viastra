-- +goose Up
-- One row per user, created by the first change. The defaults live in Go.
CREATE TABLE notification_settings (
    user_id              uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- Wall-clock times in the user's time zone. Quiet hours may cross midnight.
    quiet_start          time,
    quiet_end            time,
    check_in_time        time NOT NULL,
    -- Null turns the morning summary off.
    morning_summary_time time,
    telegram_enabled     boolean NOT NULL,
    web_push_enabled     boolean NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT statement_timestamp(),
    updated_at           timestamptz NOT NULL DEFAULT statement_timestamp(),
    CHECK ((quiet_start IS NULL) = (quiet_end IS NULL)),
    CHECK (quiet_start <> quiet_end),
    -- Whole minutes before midnight. PostgreSQL also accepts 24:00.
    CHECK (quiet_start < '24:00' AND EXTRACT(SECOND FROM quiet_start) = 0),
    CHECK (quiet_end < '24:00' AND EXTRACT(SECOND FROM quiet_end) = 0),
    CHECK (check_in_time < '24:00' AND EXTRACT(SECOND FROM check_in_time) = 0),
    CHECK (morning_summary_time < '24:00' AND EXTRACT(SECOND FROM morning_summary_time) = 0)
);

-- +goose Down
DROP TABLE notification_settings;
