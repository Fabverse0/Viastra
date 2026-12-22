-- name: SearchGoals :many
-- OFFSET 0 keeps the vector from being computed again for the rank. Snippets are
-- made after the limit, so only returned rows need one.
SELECT id, title, completed, updated_at, title_match, rank,
       ts_headline('simple', replace(description, '<', E'\x03'), sqlc.arg(query)::text::tsquery, sqlc.arg(headline_options)::text)::text AS snippet
FROM (
    SELECT id, title, description, completed, updated_at,
           (to_tsvector('simple', title) @@ sqlc.arg(query)::text::tsquery)::boolean AS title_match,
           ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
    FROM (
        SELECT id, title, description, (completed_at IS NOT NULL)::boolean AS completed, updated_at,
               to_tsvector('simple', title || ' ' || description) AS search
        FROM goals
        WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
        OFFSET 0
    ) AS documents
    WHERE search @@ sqlc.arg(query)::text::tsquery
    ORDER BY title_match DESC, rank DESC, updated_at DESC, id DESC
    LIMIT sqlc.arg(max_rows)::integer
) AS matches;

-- name: SearchMilestones :many
SELECT id, goal_id, title, due_date, completed, updated_at,
       ts_rank(search, sqlc.arg(query)::text::tsquery)::real AS rank
FROM (
    SELECT m.id, m.goal_id, m.title, m.due_date, (m.completed_at IS NOT NULL)::boolean AS completed, m.updated_at,
           to_tsvector('simple', m.title) AS search
    FROM milestones m
    JOIN goals g ON g.id = m.goal_id AND g.user_id = m.user_id
    WHERE m.user_id = sqlc.arg(user_id) AND m.archived_at IS NULL AND g.archived_at IS NULL
    OFFSET 0
) AS documents
WHERE search @@ sqlc.arg(query)::text::tsquery
ORDER BY rank DESC, updated_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;
