-- +goose Up
-- A repeating event keeps its place on the user's own days and clock, so that a lecture
-- at 08:00 stays at 08:00 after the clock changes. Its dates and times are those of the
-- first occurrence.
ALTER TABLE calendar_events
    ADD COLUMN start_time      time,
    ADD COLUMN end_time        time,
    ADD COLUMN recurrence_rule text,
    DROP CONSTRAINT calendar_events_schedule_check,
    ADD CONSTRAINT calendar_events_schedule_check CHECK (
        num_nulls(starts_at, ends_at) = 0 AND ends_at > starts_at
            AND num_nulls(start_date, end_date, start_time, end_time, recurrence_rule) = 5
        OR num_nulls(starts_at, ends_at) = 2 AND num_nulls(start_date, end_date) = 0 AND end_date >= start_date
            AND (num_nulls(start_time, end_time) = 2 OR num_nulls(start_time, end_time, recurrence_rule) = 0));

CREATE INDEX calendar_events_user_repeating_idx ON calendar_events (user_id) WHERE recurrence_rule IS NOT NULL;

-- Only occurrences that differ from the event. The key is the date that the rule gives
-- one, which stays the same when it is moved.
CREATE TABLE calendar_event_occurrences (
    event_id        uuid NOT NULL,
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    occurrence_date date NOT NULL,
    cancelled       boolean NOT NULL DEFAULT false,
    -- Where it was moved to. Null when it was only cancelled.
    start_date      date,
    end_date        date,
    start_time      time,
    end_time        time,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, occurrence_date),
    FOREIGN KEY (event_id, user_id) REFERENCES calendar_events (id, user_id),
    CHECK (cancelled OR start_date IS NOT NULL),
    CHECK (num_nulls(start_date, end_date, start_time, end_time) IN (0, 4)
           OR num_nulls(start_date, end_date) = 0 AND num_nulls(start_time, end_time) = 2),
    CHECK (end_date >= start_date)
);

CREATE INDEX calendar_event_occurrences_user_idx ON calendar_event_occurrences (user_id, occurrence_date);

-- +goose Down
DROP TABLE calendar_event_occurrences;
DELETE FROM calendar_events WHERE recurrence_rule IS NOT NULL;
ALTER TABLE calendar_events
    DROP CONSTRAINT calendar_events_schedule_check,
    DROP COLUMN start_time,
    DROP COLUMN end_time,
    DROP COLUMN recurrence_rule,
    ADD CONSTRAINT calendar_events_schedule_check CHECK (
        num_nulls(starts_at, ends_at) = 0 AND num_nulls(start_date, end_date) = 2 AND ends_at > starts_at
        OR num_nulls(starts_at, ends_at) = 2 AND num_nulls(start_date, end_date) = 0 AND end_date >= start_date);
