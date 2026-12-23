-- +goose Up
-- One browser of one user. The row is deleted, not archived, because it is the
-- address of a device and not something the user wrote. See ADR 0020.
CREATE TABLE push_subscriptions (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- A device is notified only while this session goes on. A browser has one session
    -- and one subscription at a time.
    session_id  uuid NOT NULL UNIQUE REFERENCES sessions (id) ON DELETE CASCADE,
    -- Secret. The server calls this address, so only checked ones get here.
    endpoint    text NOT NULL UNIQUE,
    p256dh      bytea NOT NULL CHECK (octet_length(p256dh) = 65),
    auth_secret bytea NOT NULL CHECK (octet_length(auth_secret) = 16),
    -- Enough to tell two devices apart, without the full user agent.
    browser     text NOT NULL,
    platform    text NOT NULL,
    -- Set when the push service refused a message for good. Nothing is sent until the
    -- device registers again.
    rejected_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT statement_timestamp(),
    updated_at  timestamptz NOT NULL DEFAULT statement_timestamp()
);

CREATE INDEX push_subscriptions_user_id_idx ON push_subscriptions (user_id);

-- The row is written before anything is sent, so its key is what keeps a second
-- server or a second call from sending the same thing again.
CREATE TABLE notification_deliveries (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The user's day, which starts at 03:00.
    day         date NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('check_in', 'morning_summary', 'weekly_summary')),
    channel     text NOT NULL CHECK (channel IN ('web_push', 'telegram')),
    claimed_at  timestamptz NOT NULL DEFAULT statement_timestamp(),
    -- Null while it is being sent, and forever if the server stopped meanwhile.
    outcome     text CHECK (outcome IN ('sent', 'nothing_to_say', 'undeliverable')),
    finished_at timestamptz,
    UNIQUE (user_id, day, kind, channel),
    CHECK ((outcome IS NULL) = (finished_at IS NULL))
);

-- +goose Down
DROP TABLE notification_deliveries;
DROP TABLE push_subscriptions;
