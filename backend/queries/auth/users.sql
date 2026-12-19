-- name: UpsertUser :one
-- Returns no row when the account is archived.
INSERT INTO users (google_id, email, name)
VALUES ($1, $2, $3)
ON CONFLICT (google_id) DO UPDATE
SET email = excluded.email,
    name = excluded.name,
    updated_at = now()
WHERE users.archived_at IS NULL
RETURNING *;
