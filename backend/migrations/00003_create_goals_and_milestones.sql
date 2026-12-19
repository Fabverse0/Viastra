-- +goose Up
CREATE TABLE goals (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    area_id         uuid NOT NULL,
    title           text NOT NULL,
    description     text NOT NULL DEFAULT '',
    start_date      date NOT NULL,
    end_date        date NOT NULL,
    status          text NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'paused', 'completed', 'cancelled')),
    progress_type   text NOT NULL CHECK (progress_type IN ('auto', 'manual')),
    -- Only used when progress_type is manual. Automatic progress is never stored.
    manual_progress smallint NOT NULL DEFAULT 0 CHECK (manual_progress BETWEEN 0 AND 100),
    completed_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    archived_at     timestamptz,
    UNIQUE (id, user_id),
    -- Including user_id makes another user's area impossible to reference.
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id),
    CHECK (end_date >= start_date),
    CHECK ((status = 'completed') = (completed_at IS NOT NULL))
);

CREATE INDEX goals_user_area_idx ON goals (user_id, area_id);

CREATE TABLE milestones (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    goal_id      uuid NOT NULL,
    title        text NOT NULL,
    due_date     date,
    position     integer NOT NULL,
    celebrate    boolean NOT NULL DEFAULT false,
    completed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    archived_at  timestamptz,
    UNIQUE (id, user_id),
    FOREIGN KEY (goal_id, user_id) REFERENCES goals (id, user_id)
);

CREATE INDEX milestones_user_goal_idx ON milestones (user_id, goal_id, position);

-- +goose Down
DROP TABLE milestones;
DROP TABLE goals;
