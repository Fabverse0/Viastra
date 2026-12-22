-- name: SearchPendingItems :many
-- OFFSET 0 keeps the vector from being computed again for the rank. Snippets are
-- made after the limit, so only returned rows need one.
SELECT id, updated_at, rank,
       ts_headline('simple', replace(content, '<', E'\x03'), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, content, updated_at, ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, content, updated_at, to_tsvector('simple', content) AS search
        FROM inbox_items
        WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL AND processed_at IS NULL
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;
