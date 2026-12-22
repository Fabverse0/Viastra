-- name: SearchTasks :many
-- Snippets are made after the limit, so only returned rows need one.
SELECT id, title, due_date, completed, updated_at, title_match, rank,
       ts_headline('simple', replace(notes, '<', E'\x03'), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, title, notes, due_date, (completed_at IS NOT NULL)::boolean AS completed, updated_at,
           (to_tsvector('simple', title) @@ sqlc.arg(query)::text::tsquery)::boolean AS title_match,
           ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM tasks
    WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
      AND search @@ sqlc.arg(query)::text::tsquery
    ORDER BY title_match DESC, rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;
