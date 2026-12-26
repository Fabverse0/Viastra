-- +goose Up
ALTER TABLE integrations
    -- Who the user is at the service, for showing which account is connected.
    ADD COLUMN account_name   text,
    -- Set while the service refuses the token, with the reason that the user sees.
    ADD COLUMN refused_at     timestamptz,
    ADD COLUMN refused_reason text CHECK (refused_reason IN ('token_refused', 'missing_permission', 'service_blocked')),
    -- Since when the service has only answered that there are too many requests.
    ADD COLUMN limited_since  timestamptz,
    ADD COLUMN synced_at      timestamptz,
    ADD COLUMN next_sync_at   timestamptz NOT NULL DEFAULT statement_timestamp(),
    -- What the service gave to ask only for changes, such as an ETag.
    ADD COLUMN sync_marker    text,
    ADD CONSTRAINT integrations_refusal_check CHECK ((refused_at IS NULL) = (refused_reason IS NULL)),
    ADD CONSTRAINT integrations_disconnected_sync_check
        CHECK (disconnected_at IS NULL OR num_nonnulls(account_name, refused_at, limited_since, sync_marker) = 0);

CREATE INDEX integrations_due_idx ON integrations (provider, next_sync_at) WHERE disconnected_at IS NULL;

ALTER TABLE timeline_events
    DROP CONSTRAINT timeline_events_source_check,
    ADD CONSTRAINT timeline_events_source_check CHECK (source IN ('app', 'github', 'wakatime'));

-- A daily number that still grows is a new event each time, and the latest one counts.
DROP INDEX timeline_events_user_entity_order_idx;
CREATE INDEX timeline_events_user_entity_order_idx
    ON timeline_events (user_id, entity_type, entity_id, COALESCE(entity_date, '-infinity'::date), event_order DESC)
    WHERE event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                         'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared',
                         'wishlist.fulfilled', 'wishlist.unfulfilled',
                         'commits.recorded', 'commits.cleared', 'coding.recorded', 'coding.cleared');

-- +goose Down
DROP INDEX timeline_events_user_entity_order_idx;
CREATE INDEX timeline_events_user_entity_order_idx
    ON timeline_events (user_id, entity_type, entity_id, COALESCE(entity_date, '-infinity'::date), event_order DESC)
    WHERE event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                         'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared',
                         'wishlist.fulfilled', 'wishlist.unfulfilled');

-- The timeline is append-only, so events of the other sources stay.
ALTER TABLE timeline_events
    DROP CONSTRAINT timeline_events_source_check,
    ADD CONSTRAINT timeline_events_source_check CHECK (source IN ('app')) NOT VALID;

DROP INDEX integrations_due_idx;
ALTER TABLE integrations
    DROP CONSTRAINT integrations_refusal_check,
    DROP CONSTRAINT integrations_disconnected_sync_check,
    DROP COLUMN account_name,
    DROP COLUMN refused_at,
    DROP COLUMN refused_reason,
    DROP COLUMN limited_since,
    DROP COLUMN synced_at,
    DROP COLUMN next_sync_at,
    DROP COLUMN sync_marker;
