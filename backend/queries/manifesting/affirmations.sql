-- name: ListAffirmations :many
SELECT * FROM affirmations
WHERE user_id = sqlc.arg(user_id) AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
ORDER BY id DESC;

-- name: GetTodaysAffirmation :one
-- What was shown since the day started stays. Otherwise the one that waited longest
-- is next, and a new one waits from its creation.
SELECT * FROM affirmations
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
ORDER BY CASE WHEN last_shown_at >= sqlc.arg(day_start)::timestamptz THEN last_shown_at END DESC NULLS LAST,
         COALESCE(last_shown_at, created_at), id
LIMIT 1;

-- name: MarkAffirmationShown :exec
UPDATE affirmations SET last_shown_at = sqlc.arg(now)::timestamptz
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id);

-- name: GetAffirmation :one
SELECT * FROM affirmations WHERE user_id = $1 AND id = $2;

-- name: CreateAffirmation :one
INSERT INTO affirmations (user_id, content, created_at)
VALUES (sqlc.arg(user_id), sqlc.arg(content), sqlc.arg(created_at))
RETURNING *;

-- name: UpdateAffirmation :one
-- A null argument keeps the stored value.
UPDATE affirmations
SET content = COALESCE(sqlc.narg(content)::text, content),
    archived_at = CASE sqlc.narg(archived)::boolean
                      WHEN true THEN COALESCE(archived_at, statement_timestamp())
                      WHEN false THEN NULL
                      ELSE archived_at
                  END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;
