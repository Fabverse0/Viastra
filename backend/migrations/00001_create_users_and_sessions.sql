-- +goose Up
CREATE TABLE users (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    google_id   text NOT NULL UNIQUE,
    email       text NOT NULL,
    name        text NOT NULL,
    time_zone   text NOT NULL DEFAULT 'Asia/Jakarta',
    locale      text NOT NULL DEFAULT 'id' CHECK (locale IN ('id', 'en')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz
);

CREATE TABLE sessions (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Only the hash is stored, so a leaked database does not expose usable cookies.
    token_hash bytea NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);

-- +goose Down
DROP TABLE sessions;
DROP TABLE users;
