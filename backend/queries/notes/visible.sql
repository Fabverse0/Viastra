-- name: ListNoteTextFields :many
SELECT id, title, CASE WHEN strpos(body, '[[') > 0 THEN body ELSE '' END AS body FROM notes WHERE user_id = $1;

-- name: SearchNotesAmong :many
-- SearchActiveNotes for some of the notes, with pages. Snippets are made after the
-- limit, so only returned rows need one.
SELECT id, title, updated_at,
       ts_headline('simple', strip_link_markers(replace(body, '<', E'\x03')), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, title, body, updated_at,
           (to_tsvector('simple', title) @@ sqlc.arg(query)::text::tsquery)::boolean AS title_match,
           ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM notes
    WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
      AND id = ANY(sqlc.arg(ids)::uuid[])
      AND search @@ sqlc.arg(query)::text::tsquery
    ORDER BY title_match DESC, rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer OFFSET sqlc.arg(skip_rows)::integer
) AS matches
ORDER BY title_match DESC, rank DESC, updated_at DESC, id DESC;

-- name: ReadNotePart :one
SELECT id, title, substr(body, sqlc.arg(skip_chars)::integer + 1, sqlc.arg(max_chars)::integer)::text AS part,
       length(body)::integer AS body_length, updated_at
FROM notes
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id) AND archived_at IS NULL;

-- name: ArchiveNote :execrows
UPDATE notes
SET archived_at = COALESCE(archived_at, statement_timestamp()), updated_at = statement_timestamp()
WHERE user_id = $1 AND id = $2;
