-- name: SearchEvents :many
-- OFFSET 0 keeps the vector from being computed again for the rank. Snippets are
-- made after the limit, so only returned rows need one.
SELECT id, title, starts_at, start_date, updated_at, title_match, rank,
       ts_headline('simple', replace(notes, '<', E'\x03'), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, title, notes, starts_at, start_date, updated_at,
           (to_tsvector('simple', title) @@ sqlc.arg(query)::text::tsquery)::boolean AS title_match,
           ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, title, notes, starts_at, start_date, updated_at, to_tsvector('simple', title || ' ' || notes) AS search
        FROM calendar_events
        WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY title_match DESC, rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;
