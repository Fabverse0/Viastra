-- +goose Up
-- When the user means to work on a one-off task. The due date is separate. The date is
-- the user's own day, which starts at 03:00, and the times are on their clock, so a
-- plan stays on its day when they move to another time zone. An end that is not later
-- than the start is the next time the clock shows it.
ALTER TABLE tasks
    ADD COLUMN planned_date  date,
    ADD COLUMN planned_start time,
    ADD COLUMN planned_end   time,
    ADD CONSTRAINT tasks_plan_check CHECK (
        num_nulls(planned_date, planned_start, planned_end) = 3
        OR num_nulls(planned_date, planned_start, planned_end) = 0 AND planned_start <> planned_end),
    ADD CONSTRAINT tasks_plan_once_check CHECK (recurrence_rule IS NULL OR planned_date IS NULL);

CREATE INDEX tasks_user_planned_idx ON tasks (user_id, planned_date) WHERE planned_date IS NOT NULL;

-- Where an occurrence was moved to, with or without hours. The occurrence keeps its
-- original date as its key, so its status stays with it. A row can now be open because
-- it was moved, and not only because the user took back a tick or a skip.
ALTER TABLE task_occurrences
    ADD COLUMN planned_date  date,
    ADD COLUMN planned_start time,
    ADD COLUMN planned_end   time,
    ADD CONSTRAINT task_occurrences_plan_check CHECK (
        num_nulls(planned_start, planned_end) = 2
        OR num_nulls(planned_date, planned_start, planned_end) = 0 AND planned_start <> planned_end);

-- Two occurrences of a task are never moved to the same day.
CREATE UNIQUE INDEX task_occurrences_moved_idx ON task_occurrences (task_id, planned_date) WHERE planned_date <> occurrence_date;
CREATE INDEX task_occurrences_user_planned_idx ON task_occurrences (user_id, planned_date) WHERE planned_date IS NOT NULL;

-- +goose Down
ALTER TABLE task_occurrences
    DROP COLUMN planned_date,
    DROP COLUMN planned_start,
    DROP COLUMN planned_end;
ALTER TABLE tasks
    DROP COLUMN planned_date,
    DROP COLUMN planned_start,
    DROP COLUMN planned_end;
