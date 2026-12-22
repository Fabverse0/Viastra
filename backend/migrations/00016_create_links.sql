-- +goose Up
-- An index of the links in stored texts, written again whenever a text is saved.
-- Both ends are rows of other modules, so there are no foreign keys. A target may
-- not exist, or belong to someone else. Reading looks it up as the user's own.
CREATE TABLE links (
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source_type text NOT NULL,
    source_id   uuid NOT NULL,
    target_type text NOT NULL,
    target_id   uuid NOT NULL,
    -- The order in which the text first mentions its targets.
    position    integer NOT NULL,
    PRIMARY KEY (user_id, source_type, source_id, target_type, target_id)
);

CREATE INDEX links_user_target_idx ON links (user_id, target_type, target_id, source_id DESC);

-- +goose Down
DROP TABLE links;
