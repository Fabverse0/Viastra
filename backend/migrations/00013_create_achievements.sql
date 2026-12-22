-- +goose Up
CREATE TABLE achievements (
    id                 uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id            uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source             text NOT NULL CHECK (source IN ('auto', 'manual')),
    -- An automatic achievement comes from a goal, or from one of its milestones.
    goal_id            uuid,
    milestone_id       uuid,
    area_id            uuid,
    title              text NOT NULL,
    description        text NOT NULL DEFAULT '',
    achieved_on        date NOT NULL,
    evidence           jsonb NOT NULL DEFAULT '[]'
                       CHECK (jsonb_typeof(evidence) = 'array' AND jsonb_array_length(evidence) <= 10),
    in_cv              boolean NOT NULL DEFAULT false,
    in_portfolio       boolean NOT NULL DEFAULT false,
    linkedin_posted_on date,
    -- An automatic achievement takes these from its origin until the user edits them.
    title_edited       boolean NOT NULL DEFAULT false,
    area_edited        boolean NOT NULL DEFAULT false,
    date_edited        boolean NOT NULL DEFAULT false,
    -- Set while the origin is not completed. archived_at is the user's own choice,
    -- so completing the origin again must not touch it.
    withdrawn_at       timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    archived_at        timestamptz,
    UNIQUE (id, user_id),
    -- Including user_id makes another user's rows impossible to reference.
    FOREIGN KEY (goal_id, user_id) REFERENCES goals (id, user_id),
    FOREIGN KEY (milestone_id, user_id) REFERENCES milestones (id, user_id),
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id),
    CHECK ((source = 'auto') = (goal_id IS NOT NULL)),
    CHECK (milestone_id IS NULL OR goal_id IS NOT NULL),
    CHECK (source = 'auto' OR withdrawn_at IS NULL)
);

-- One achievement per origin. The goal itself is the origin without a milestone.
CREATE UNIQUE INDEX achievements_origin_idx
    ON achievements (user_id, goal_id, milestone_id) NULLS NOT DISTINCT
    WHERE source = 'auto';

CREATE INDEX achievements_user_date_idx ON achievements (user_id, achieved_on DESC, id DESC);

-- Subtracting the boundary hour gives the user's day, which changes at 03.00.
INSERT INTO achievements (user_id, source, goal_id, milestone_id, area_id, title, achieved_on)
SELECT done.user_id, 'auto', done.goal_id, done.milestone_id, done.area_id, done.title,
       ((done.completed_at AT TIME ZONE u.time_zone) - interval '3 hours')::date
FROM (
    SELECT user_id, id AS goal_id, NULL::uuid AS milestone_id, area_id, title, completed_at
    FROM goals
    WHERE completed_at IS NOT NULL
    UNION ALL
    SELECT m.user_id, m.goal_id, m.id, g.area_id, m.title, m.completed_at
    FROM milestones m
    JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
    WHERE m.completed_at IS NOT NULL AND m.celebrate
) AS done
JOIN users u ON u.id = done.user_id
ORDER BY done.completed_at;

-- +goose Down
DROP TABLE achievements;
