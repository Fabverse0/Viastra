-- +goose Up
-- What an AI program wants to add. Nothing here is the user's data until they accept
-- it, and only the columns about the decision ever change. See ADR 0022.
CREATE TABLE ai_proposals (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_id    uuid NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('task', 'note', 'achievement')),
    title       text NOT NULL,
    content     text NOT NULL DEFAULT '',
    area_id     uuid,
    -- When a task is due, or the day of an achievement.
    item_date   date,
    -- A hash of the columns above, to notice a repeated request.
    fingerprint bytea NOT NULL,
    status      text NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'accepted', 'rejected', 'undone')),
    -- What accepting made. It lives in another module's table, so there is no foreign key.
    result_id   uuid,
    created_at  timestamptz NOT NULL DEFAULT statement_timestamp(),
    decided_at  timestamptz,
    undone_at   timestamptz,
    FOREIGN KEY (token_id, user_id) REFERENCES ai_tokens (id, user_id),
    FOREIGN KEY (area_id, user_id) REFERENCES areas (id, user_id),
    CHECK (kind <> 'note' OR (area_id IS NULL AND item_date IS NULL)),
    CHECK (kind <> 'achievement' OR item_date IS NOT NULL),
    CHECK ((status = 'pending') = (decided_at IS NULL)),
    CHECK ((status IN ('accepted', 'undone')) = (result_id IS NOT NULL)),
    CHECK ((status = 'undone') = (undone_at IS NOT NULL))
);

CREATE INDEX ai_proposals_user_idx ON ai_proposals (user_id, status, id DESC);
CREATE UNIQUE INDEX ai_proposals_pending_idx ON ai_proposals (token_id, fingerprint) WHERE status = 'pending';

-- +goose Down
DROP TABLE ai_proposals;
