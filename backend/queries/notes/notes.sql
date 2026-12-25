-- name: ListNotes :many
-- Only the start of a long body is tidied. A link that the cut left open is dropped,
-- because it would show a piece of its ID. U+0004 is what strip_link_markers puts
-- around labels.
SELECT id, title, left(replace(strip_link_markers(
           CASE WHEN length(left(body, 1001)) > 1000 THEN regexp_replace(left(body, 1000), '\[\[[^][\r\n]*\]?$', '') ELSE body END
       ), E'\x04', ''), 200)::text AS excerpt, updated_at, archived_at
FROM notes
WHERE user_id = sqlc.arg(user_id)
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (updated_at, id) < (sqlc.arg(before_updated_at)::timestamptz, sqlc.arg(before_id)::uuid)
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: SearchNotes :many
SELECT id, title, left(replace(strip_link_markers(
           CASE WHEN length(left(body, 1001)) > 1000 THEN regexp_replace(left(body, 1000), '\[\[[^][\r\n]*\]?$', '') ELSE body END
       ), E'\x04', ''), 200)::text AS excerpt, updated_at, archived_at
FROM notes
WHERE user_id = sqlc.arg(user_id)
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (updated_at, id) < (sqlc.arg(before_updated_at)::timestamptz, sqlc.arg(before_id)::uuid)
  AND search @@ sqlc.arg(query)::text::tsquery
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: GetNote :one
SELECT id, title, body, frontmatter, created_at, updated_at, archived_at
FROM notes
WHERE user_id = $1 AND id = $2;

-- name: GetNoteVersionForUpdate :one
SELECT updated_at FROM notes WHERE user_id = $1 AND id = $2 FOR UPDATE;

-- name: CreateNote :one
INSERT INTO notes (user_id, title, body, frontmatter)
VALUES ($1, $2, $3, $4)
RETURNING id, title, body, frontmatter, created_at, updated_at, archived_at;

-- name: UpdateNote :one
-- A null argument keeps the stored value. Every column on the right of SET is
-- the old value, so updated_at can tell whether anything differs. Frontmatter is
-- compared as text because jsonb calls 1 and 1.0 equal but stores them differently.
UPDATE notes
SET title = COALESCE(sqlc.narg(title)::text, title),
    body = COALESCE(sqlc.narg(body)::text, body),
    frontmatter = COALESCE(sqlc.narg(frontmatter)::jsonb, frontmatter),
    archived_at = CASE sqlc.narg(archived)::boolean
                      WHEN true THEN COALESCE(archived_at, statement_timestamp())
                      WHEN false THEN NULL
                      ELSE archived_at
                  END,
    updated_at = CASE
        WHEN (title, body, frontmatter::text, archived_at IS NOT NULL) IS DISTINCT FROM (
            COALESCE(sqlc.narg(title)::text, title),
            COALESCE(sqlc.narg(body)::text, body),
            COALESCE(sqlc.narg(frontmatter)::jsonb, frontmatter)::text,
            COALESCE(sqlc.narg(archived)::boolean, archived_at IS NOT NULL)
        ) THEN statement_timestamp()
        ELSE updated_at
    END
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING id, title, body, frontmatter, created_at, updated_at, archived_at;
