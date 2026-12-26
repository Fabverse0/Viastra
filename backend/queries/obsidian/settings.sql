-- name: GetSettings :one
SELECT * FROM obsidian_settings WHERE user_id = $1;

-- name: SaveSettings :exec
-- Connecting names the repository again, so the folder has to be looked at again.
INSERT INTO obsidian_settings (user_id, repository, folder, parts)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE SET
    repository = excluded.repository,
    folder = excluded.folder,
    parts = excluded.parts,
    claimed = false,
    version = obsidian_settings.version + 1,
    updated_at = now();

-- name: UpdateSettings :one
UPDATE obsidian_settings
SET folder = COALESCE(sqlc.narg(folder), folder),
    parts = COALESCE(sqlc.narg(parts)::text[], parts),
    claimed = claimed AND folder = COALESCE(sqlc.narg(folder), folder),
    version = version + 1,
    updated_at = now()
WHERE user_id = sqlc.arg(user_id)
RETURNING *;

-- name: HoldSettings :one
-- Keeps the user from changing what is sent until the transaction ends.
SELECT version FROM obsidian_settings WHERE user_id = $1 FOR SHARE;

-- name: SetClaimed :exec
UPDATE obsidian_settings SET claimed = true
WHERE user_id = $1 AND version = $2 AND NOT claimed;
