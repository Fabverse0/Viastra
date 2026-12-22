-- name: ExportProfile :one
-- The Google id is left out on purpose: it identifies a login, not the person.
SELECT id, email, name, time_zone, locale, created_at, updated_at, archived_at
FROM users
WHERE id = $1;
