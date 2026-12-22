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

-- name: UpdateProfile :one
-- A null argument keeps the stored value. One statement, so that concurrent
-- edits of different fields both survive.
UPDATE users
SET time_zone = COALESCE(sqlc.narg(time_zone), time_zone),
    locale = COALESCE(sqlc.narg(locale), locale),
    updated_at = statement_timestamp()
WHERE id = sqlc.arg(id)
  AND archived_at IS NULL
RETURNING *;

-- name: TimeZoneExists :one
-- The comparison is case-sensitive on every operating system, unlike loading a
-- zone file from a case-insensitive file system.
SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_timezone_names WHERE name = sqlc.arg(name)::text);
