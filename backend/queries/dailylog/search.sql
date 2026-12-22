-- name: SearchLogs :many
-- OFFSET 0 keeps the vector from being computed again for the rank. Snippets are
-- made after the limit, so only returned rows need one.
SELECT id, log_date, updated_at, rank,
       ts_headline('simple', content, sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, log_date, content, updated_at, ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, log_date, note || E'\n' || gratitude AS content, updated_at,
               to_tsvector('simple', note || E'\n' || gratitude) AS search
        FROM daily_logs
        WHERE user_id = sqlc.arg(user_id)
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;
