-- +goose Up
CREATE TABLE integrations (
    id                      uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id                 uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider                text NOT NULL CHECK (provider ~ '^[a-z][a-z0-9_]{0,31}$'),
    -- What the user allowed, in the provider's own words.
    scopes                  text[] NOT NULL,
    -- Encrypted for this user, provider and column, see ADR 0014.
    access_token            bytea,
    refresh_token           bytea,
    access_token_expires_at timestamptz,
    -- Goes up whenever the tokens change, so that a late refresh is noticed.
    token_version           integer NOT NULL DEFAULT 1,
    connected_at            timestamptz NOT NULL DEFAULT statement_timestamp(),
    disconnected_at         timestamptz,
    -- Set while no configured key opens the tokens.
    unreadable_since        timestamptz,
    UNIQUE (user_id, provider),
    -- A disconnected row keeps no token and no access.
    CHECK (CASE
        WHEN disconnected_at IS NULL THEN access_token IS NOT NULL
        ELSE num_nonnulls(access_token, refresh_token, access_token_expires_at, unreadable_since) = 0 AND scopes = '{}'
    END)
);

-- +goose Down
DROP TABLE integrations;
