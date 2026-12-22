-- +goose Up
CREATE TABLE affirmations (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    content      text NOT NULL,
    -- When it was added, or brought back from the archive on a later day. It takes
    -- its turn from the next day on, so that today's affirmation does not change.
    active_since timestamptz NOT NULL DEFAULT now(),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    archived_at  timestamptz,
    UNIQUE (id, user_id)
);

CREATE INDEX affirmations_user_idx ON affirmations (user_id, id);

CREATE TABLE vision_items (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    area_id     uuid,
    title       text NOT NULL,
    description text NOT NULL DEFAULT '',
    image_url   text,
    position    integer NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    UNIQUE (id, user_id),
    -- Including user_id makes another user's area impossible to reference.
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id)
);

CREATE INDEX vision_items_user_position_idx ON vision_items (user_id, position);

CREATE TABLE wishlist_items (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title            text NOT NULL,
    description      text NOT NULL DEFAULT '',
    url              text,
    -- The same range as goals.target_value, which a promotion can copy it to.
    estimated_price  numeric CHECK (estimated_price > 0 AND estimated_price <= 999999999999.99 AND scale(estimated_price) <= 2),
    -- The item is the reward for this goal. Whether it is locked follows from the
    -- goal's status and is never stored.
    reward_goal_id   uuid,
    -- The goal that this item became.
    promoted_goal_id uuid,
    fulfilled_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    archived_at      timestamptz,
    UNIQUE (id, user_id),
    FOREIGN KEY (reward_goal_id, user_id) REFERENCES goals (id, user_id),
    FOREIGN KEY (promoted_goal_id, user_id) REFERENCES goals (id, user_id)
);

CREATE INDEX wishlist_items_user_idx ON wishlist_items (user_id, id);

ALTER TABLE inbox_items
    DROP CONSTRAINT inbox_items_result_type_check,
    ADD CONSTRAINT inbox_items_result_type_check
        CHECK (result_type IN ('task', 'note', 'achievement', 'wishlist_item'));

-- The timeline looks up the latest state of a wish the same way as that of a goal.
DROP INDEX timeline_events_user_entity_order_idx;
CREATE INDEX timeline_events_user_entity_order_idx
    ON timeline_events (user_id, entity_type, entity_id, COALESCE(entity_date, '-infinity'::date), event_order DESC)
    WHERE event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                         'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared',
                         'wishlist.fulfilled', 'wishlist.unfulfilled');

-- +goose Down
DROP INDEX timeline_events_user_entity_order_idx;
CREATE INDEX timeline_events_user_entity_order_idx
    ON timeline_events (user_id, entity_type, entity_id, COALESCE(entity_date, '-infinity'::date), event_order DESC)
    WHERE event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                         'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared');

-- The old constraint does not know these results, so the items wait in the inbox
-- again. Their text is all that is left of a wish.
UPDATE inbox_items SET result_type = NULL, result_id = NULL, processed_at = NULL
WHERE result_type IN ('achievement', 'wishlist_item');
ALTER TABLE inbox_items
    DROP CONSTRAINT inbox_items_result_type_check,
    ADD CONSTRAINT inbox_items_result_type_check CHECK (result_type IN ('task', 'note'));

DROP TABLE wishlist_items;
DROP TABLE vision_items;
DROP TABLE affirmations;
