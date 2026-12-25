-- +goose Up
-- Every call of a tool of the MCP server. It never holds what was asked or answered.
-- A job deletes old rows. See ADR 0022.
CREATE TABLE ai_activity (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_id   uuid NOT NULL,
    tool       text NOT NULL,
    -- The kinds of data in the answer.
    kinds      text[] NOT NULL,
    results    integer NOT NULL CHECK (results >= 0),
    -- limited means there were too many calls, and is written once a minute.
    outcome    text NOT NULL CHECK (outcome IN ('ok', 'refused', 'failed', 'limited')),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    FOREIGN KEY (token_id, user_id) REFERENCES ai_tokens (id, user_id)
);

CREATE INDEX ai_activity_user_idx ON ai_activity (user_id, id DESC);
CREATE INDEX ai_activity_created_idx ON ai_activity (created_at);

-- +goose Down
DROP TABLE ai_activity;
