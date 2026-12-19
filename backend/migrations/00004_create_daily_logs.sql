-- +goose Up
CREATE TABLE daily_logs (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The user's own day, which changes at 03.00 local time.
    log_date   date NOT NULL,
    mood       smallint CHECK (mood BETWEEN 1 AND 5),
    mood_tags  text[] NOT NULL DEFAULT '{}',
    note       text NOT NULL DEFAULT '',
    gratitude  text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, log_date)
);

-- +goose Down
DROP TABLE daily_logs;
