-- +goose Up
CREATE TABLE tasks (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- A task belongs to a milestone, to an area, or to neither. Through a
    -- milestone it already has a goal and an area, so both would be redundant.
    area_id          uuid,
    milestone_id     uuid,
    title            text NOT NULL,
    notes            text NOT NULL DEFAULT '',
    due_date         date,
    -- A recurring task has a rule and the date the rule counts from. Its
    -- occurrences are computed, so it has no due date and never completes.
    recurrence_rule  text,
    recurrence_start date,
    completed_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    archived_at      timestamptz,
    UNIQUE (id, user_id),
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id),
    FOREIGN KEY (milestone_id, user_id) REFERENCES milestones (id, user_id),
    CHECK (area_id IS NULL OR milestone_id IS NULL),
    CHECK ((recurrence_rule IS NULL) = (recurrence_start IS NULL)),
    CHECK (recurrence_rule IS NULL OR (due_date IS NULL AND completed_at IS NULL))
);

CREATE INDEX tasks_user_updated_idx ON tasks (user_id, updated_at DESC, id DESC);
CREATE INDEX tasks_user_area_idx ON tasks (user_id, area_id);
CREATE INDEX tasks_user_due_idx ON tasks (user_id, due_date);
CREATE INDEX tasks_user_completed_idx ON tasks (user_id, completed_at);
CREATE INDEX tasks_user_milestone_idx ON tasks (user_id, milestone_id);

-- Only occurrences the user has touched. The rest are computed from the rule.
CREATE TABLE task_occurrences (
    task_id         uuid NOT NULL,
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    occurrence_date date NOT NULL,
    -- open means the user took back an earlier tick or skip.
    status          text NOT NULL CHECK (status IN ('done', 'skipped', 'open')),
    completed_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (task_id, occurrence_date),
    FOREIGN KEY (task_id, user_id) REFERENCES tasks (id, user_id),
    CHECK ((status = 'done') = (completed_at IS NOT NULL))
);

CREATE INDEX task_occurrences_user_date_idx ON task_occurrences (user_id, occurrence_date);

-- The position doubles as the limit of three focus tasks per day.
CREATE TABLE daily_focus (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    focus_date date NOT NULL,
    position   smallint NOT NULL CHECK (position BETWEEN 1 AND 3),
    task_id    uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, focus_date, position),
    UNIQUE (user_id, focus_date, task_id),
    FOREIGN KEY (task_id, user_id) REFERENCES tasks (id, user_id)
);

-- +goose Down
DROP TABLE daily_focus;
DROP TABLE task_occurrences;
DROP TABLE tasks;
