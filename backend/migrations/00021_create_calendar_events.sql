-- +goose Up
-- An event has hours, or lasts one or more whole days. Hours are instants, because a
-- meeting stays at its moment when the user moves to another time zone. Whole days are
-- the user's own, which start at 03:00.
CREATE TABLE calendar_events (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    area_id     uuid,
    title       text NOT NULL,
    notes       text NOT NULL DEFAULT '',
    starts_at   timestamptz,
    ends_at     timestamptz,
    start_date  date,
    end_date    date,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    UNIQUE (id, user_id),
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id),
    CONSTRAINT calendar_events_schedule_check CHECK (
        num_nulls(starts_at, ends_at) = 0 AND num_nulls(start_date, end_date) = 2 AND ends_at > starts_at
        OR num_nulls(starts_at, ends_at) = 2 AND num_nulls(start_date, end_date) = 0 AND end_date >= start_date)
);

CREATE INDEX calendar_events_user_starts_idx ON calendar_events (user_id, starts_at);
CREATE INDEX calendar_events_user_date_idx ON calendar_events (user_id, start_date);
CREATE INDEX calendar_events_area_idx ON calendar_events (area_id, user_id);
CREATE INDEX calendar_events_user_updated_idx ON calendar_events (user_id, updated_at DESC, id DESC);

-- +goose Down
DROP TABLE calendar_events;
