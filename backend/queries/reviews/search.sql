-- name: SearchReviews :many
-- OFFSET 0 keeps the vector from being computed again for the rank. Snippets are
-- made after the limit, so only returned rows need one.
SELECT id, kind, period_start, completed, updated_at, rank,
       ts_headline('simple', body, sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, kind, period_start, completed, body, updated_at,
           ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, kind, period_start, (completed_at IS NOT NULL)::boolean AS completed,
               content || E'\n' || next_focus AS body, updated_at,
               to_tsvector('simple', content || E'\n' || next_focus) AS search
        FROM reviews
        WHERE user_id = sqlc.arg(user_id)
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;
