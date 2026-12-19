-- +goose Up
CREATE TABLE inbox_items (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    content      text NOT NULL,
    source       text NOT NULL DEFAULT 'app' CHECK (source IN ('app', 'telegram', 'mcp')),
    -- What the item became. The target lives in another module's table, so
    -- there is no foreign key.
    result_type  text CHECK (result_type IN ('task', 'note')),
    result_id    uuid,
    processed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    archived_at  timestamptz,
    UNIQUE (id, user_id),
    CHECK ((result_type IS NULL) = (result_id IS NULL)),
    CHECK ((result_type IS NULL) = (processed_at IS NULL))
);

CREATE INDEX inbox_items_user_created_idx ON inbox_items (user_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE inbox_items;
