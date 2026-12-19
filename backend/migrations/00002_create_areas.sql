-- +goose Up
CREATE TABLE areas (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text NOT NULL,
    color       text NOT NULL,
    icon        text NOT NULL,
    position    integer NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    UNIQUE (id, user_id)
);

CREATE UNIQUE INDEX areas_active_name_idx ON areas (user_id, lower(name))
WHERE archived_at IS NULL;

CREATE INDEX areas_user_position_idx ON areas (user_id, position);

-- +goose Down
DROP TABLE areas;
