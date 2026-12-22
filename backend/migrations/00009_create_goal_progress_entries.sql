-- +goose Up
ALTER TABLE goals
    DROP CONSTRAINT goals_progress_type_check,
    ADD COLUMN target_value numeric CHECK (target_value > 0 AND target_value <= 999999999999.99 AND scale(target_value) <= 2),
    ADD COLUMN unit text NOT NULL DEFAULT '' CHECK (char_length(unit) <= 50),
    ADD CONSTRAINT goals_progress_type_check CHECK (progress_type IN ('auto', 'manual', 'target')),
    ADD CONSTRAINT goals_target_required CHECK (progress_type <> 'target' OR target_value IS NOT NULL);

CREATE TABLE goal_progress_entries (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    goal_id     uuid NOT NULL,
    value       numeric NOT NULL CHECK (value > 0 AND value <= 999999999999.99 AND scale(value) <= 2),
    note        text NOT NULL DEFAULT '' CHECK (char_length(note) <= 10000),
    entry_date  date NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    FOREIGN KEY (goal_id, user_id) REFERENCES goals (id, user_id)
);

CREATE INDEX goal_progress_entries_page_idx
    ON goal_progress_entries (user_id, goal_id, (archived_at IS NOT NULL), entry_date DESC, id DESC);

-- +goose Down
WITH totals AS (
    SELECT user_id, goal_id, sum(value) AS current_value
    FROM goal_progress_entries WHERE archived_at IS NULL
    GROUP BY user_id, goal_id
)
UPDATE goals AS g
SET progress_type = 'manual',
    manual_progress = LEAST(100, div(100 * COALESCE(
        (SELECT t.current_value FROM totals t WHERE t.user_id = g.user_id AND t.goal_id = g.id), 0
    ), g.target_value))::smallint
WHERE g.progress_type = 'target';

DROP TABLE goal_progress_entries;
ALTER TABLE goals
    DROP CONSTRAINT goals_progress_type_check,
    DROP CONSTRAINT goals_target_required,
    DROP COLUMN target_value,
    DROP COLUMN unit,
    ADD CONSTRAINT goals_progress_type_check CHECK (progress_type IN ('auto', 'manual'));
