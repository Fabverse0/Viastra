-- +goose Up
CREATE TABLE timeline_events (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    event_order bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    event_type  text NOT NULL,
    source      text NOT NULL DEFAULT 'app' CHECK (source IN ('app')),
    entity_type text NOT NULL,
    entity_id   uuid NOT NULL,
    entity_date date,
    payload     jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX timeline_events_user_chronology_idx
    ON timeline_events (user_id, occurred_at DESC, event_order DESC);

CREATE INDEX timeline_events_user_entity_order_idx
    ON timeline_events (user_id, entity_type, entity_id, COALESCE(entity_date, '-infinity'::date), event_order DESC)
    WHERE event_type IN ('task.completed', 'task.reopened', 'milestone.completed', 'milestone.reopened',
                         'goal.completed', 'goal.reopened', 'mood.recorded', 'mood.cleared');

-- +goose StatementBegin
CREATE FUNCTION protect_timeline_events() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    -- The users foreign key performs its cascade from inside a trigger.
    IF TG_OP = 'DELETE' AND pg_trigger_depth() > 1 THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'timeline events are append-only' USING ERRCODE = '55000';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER timeline_events_no_changes
    BEFORE UPDATE OR DELETE ON timeline_events
    FOR EACH ROW EXECUTE FUNCTION protect_timeline_events();

CREATE TRIGGER timeline_events_no_truncate
    BEFORE TRUNCATE ON timeline_events
    FOR EACH STATEMENT EXECUTE FUNCTION protect_timeline_events();

-- +goose Down
DROP TABLE timeline_events;
DROP FUNCTION protect_timeline_events();
