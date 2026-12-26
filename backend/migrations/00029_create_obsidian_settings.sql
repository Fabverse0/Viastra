-- +goose Up
-- What the Obsidian connection sends and where. It stays when the user disconnects.
CREATE TABLE obsidian_settings (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    repository text NOT NULL,
    folder     text NOT NULL,
    parts      text[] NOT NULL,
    -- Set once the folder holds what this server wrote. Before that, a folder with
    -- other files is refused.
    claimed    boolean NOT NULL DEFAULT false,
    -- Goes up with every change, so that a sync under way does not send what was
    -- switched off meanwhile.
    version    integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE obsidian_settings;
