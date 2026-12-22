-- name: SearchAffirmations :many
-- OFFSET 0 keeps the vector from being computed again for the rank. Snippets are
-- made after the limit, so only returned rows need one. ts_headline leaves out what
-- looks like an HTML tag, so a "<" goes through it as another character.
SELECT id, updated_at, rank,
       ts_headline('simple', replace(content, '<', E'\x03'), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, content, updated_at, ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, content, updated_at, to_tsvector('simple', content) AS search
        FROM affirmations
        WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;

-- name: SearchVisionItems :many
SELECT id, title, updated_at, title_match, rank,
       ts_headline('simple', replace(description, '<', E'\x03'), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, title, description, updated_at,
           (to_tsvector('simple', title) @@ sqlc.arg(query)::text::tsquery)::boolean AS title_match,
           ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, title, description, updated_at, to_tsvector('simple', title || ' ' || description) AS search
        FROM vision_items
        WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY title_match DESC, rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;

-- name: SearchWishlistItems :many
SELECT id, title, fulfilled, updated_at, title_match, rank,
       ts_headline('simple', replace(description, '<', E'\x03'), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, title, description, fulfilled, updated_at,
           (to_tsvector('simple', title) @@ sqlc.arg(query)::text::tsquery)::boolean AS title_match,
           ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, title, description, (fulfilled_at IS NOT NULL)::boolean AS fulfilled, updated_at,
               to_tsvector('simple', title || ' ' || description) AS search
        FROM wishlist_items
        WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY title_match DESC, rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;
