-- name: LockNotionImport :exec
SELECT pg_advisory_xact_lock(hashtextextended('notion:' || sqlc.arg(user_id)::uuid::text, 0));

-- name: ListNotionNotes :many
-- A page that somehow became two notes counts once, preferably as the one in use.
SELECT DISTINCT ON (notion_id) (frontmatter ->> 'notion_id')::text AS notion_id, id
FROM notes
WHERE user_id = $1 AND jsonb_typeof(frontmatter -> 'notion_id') = 'string'
ORDER BY notion_id, archived_at DESC NULLS FIRST, id;

-- name: NewNoteIDs :many
SELECT uuidv7()::uuid AS id FROM generate_series(1, sqlc.arg(amount)::integer);
