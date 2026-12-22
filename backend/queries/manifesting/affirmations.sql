-- name: ListAffirmations :many
SELECT * FROM affirmations
WHERE user_id = sqlc.arg(user_id) AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
ORDER BY id DESC;

-- name: ListRotation :many
-- What was archived today keeps its turn, so that the others keep theirs.
SELECT * FROM affirmations
WHERE user_id = sqlc.arg(user_id) AND (archived_at IS NULL OR archived_at >= sqlc.arg(day_start)::timestamptz)
ORDER BY id;

-- name: GetAffirmation :one
SELECT * FROM affirmations WHERE user_id = $1 AND id = $2;

-- name: CreateAffirmation :one
INSERT INTO affirmations (user_id, content, active_since)
VALUES (sqlc.arg(user_id), sqlc.arg(content), sqlc.arg(now))
RETURNING *;

-- name: UpdateAffirmation :one
-- A null argument keeps the stored value. An item restored on the day it was
-- archived never left the rotation.
UPDATE affirmations
SET content = COALESCE(sqlc.narg(content)::text, content),
    active_since = CASE WHEN NOT sqlc.narg(archived)::boolean AND archived_at < sqlc.arg(day_start)::timestamptz
                        THEN sqlc.arg(now)::timestamptz ELSE active_since END,
    archived_at = CASE sqlc.narg(archived)::boolean
                      WHEN true THEN COALESCE(archived_at, sqlc.arg(now)::timestamptz)
                      WHEN false THEN NULL
                      ELSE archived_at
                  END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;
