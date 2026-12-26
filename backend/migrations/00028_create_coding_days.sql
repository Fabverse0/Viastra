-- +goose Up
CREATE TABLE coding_days (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The user's day, which starts at 03:00.
    day            date NOT NULL,
    last_active_at timestamptz NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    UNIQUE (user_id, day)
);

-- A day without rows here was corrected to nothing. The total is always computed.
CREATE TABLE coding_times (
    coding_day_id uuid NOT NULL,
    user_id       uuid NOT NULL,
    project       text NOT NULL,
    -- A day has up to 25 hours when the clock is turned back.
    seconds       integer NOT NULL CHECK (seconds BETWEEN 1 AND 90000),
    PRIMARY KEY (coding_day_id, project),
    FOREIGN KEY (coding_day_id, user_id) REFERENCES coding_days (id, user_id) ON DELETE CASCADE
);

CREATE INDEX coding_times_user_idx ON coding_times (user_id, coding_day_id);

-- +goose Down
DROP TABLE coding_times;
DROP TABLE coding_days;
