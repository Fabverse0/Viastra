-- +goose Up
-- What an AI program of the user sends to the MCP server. See ADR 0022.
CREATE TABLE ai_tokens (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text NOT NULL,
    -- Only the hash is stored, so a leaked database does not expose usable tokens.
    token_hash   bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    -- What is open. Everything that is not listed stays closed.
    kinds        text[] NOT NULL CHECK (kinds <@ ARRAY[
        'goals', 'tasks', 'notes', 'timeline', 'daily_log', 'mood', 'reviews', 'achievements'
    ]),
    -- Whether tasks and achievements that belong to no area are open.
    without_area boolean NOT NULL,
    may_propose  boolean NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT statement_timestamp(),
    expires_at   timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at   timestamptz,
    UNIQUE (id, user_id)
);

CREATE INDEX ai_tokens_user_idx ON ai_tokens (user_id, id DESC);

CREATE TABLE ai_token_areas (
    token_id uuid NOT NULL,
    user_id  uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    area_id  uuid NOT NULL,
    PRIMARY KEY (token_id, area_id),
    FOREIGN KEY (token_id, user_id) REFERENCES ai_tokens (id, user_id) ON DELETE CASCADE,
    -- Including user_id makes another user's area impossible to reference.
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id)
);

-- +goose Down
DROP TABLE ai_token_areas;
DROP TABLE ai_tokens;
