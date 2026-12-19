-- +goose Up
CREATE TABLE notes (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title       text NOT NULL,
    body        text NOT NULL DEFAULT '',
    frontmatter jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(frontmatter) = 'object'),
    -- The simple configuration works for mixed Indonesian and English text.
    search      tsvector NOT NULL GENERATED ALWAYS AS (to_tsvector('simple', title || ' ' || body)) STORED,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    UNIQUE (id, user_id)
);

CREATE INDEX notes_user_updated_idx ON notes (user_id, updated_at DESC, id DESC);
CREATE INDEX notes_search_idx ON notes USING gin (search);

-- +goose Down
DROP TABLE notes;
