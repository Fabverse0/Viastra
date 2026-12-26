-- name: GetReview :one
SELECT id, kind, period_start, content, next_focus, completed_at, updated_at
FROM reviews
WHERE user_id = $1 AND kind = $2 AND period_start = $3;

-- name: ListReviews :many
SELECT id, kind, period_start, content, next_focus, completed_at, updated_at
FROM reviews
WHERE user_id = sqlc.arg(user_id) AND kind = sqlc.arg(kind)
  AND period_start < sqlc.arg(before_date)::date
ORDER BY period_start DESC
LIMIT sqlc.arg(max_rows);

-- name: ListPreviousFocus :many
SELECT kind, next_focus FROM reviews
WHERE user_id = sqlc.arg(user_id) AND next_focus <> ''
  AND ((kind = 'weekly' AND period_start = sqlc.arg(previous_week)::date)
    OR (kind = 'monthly' AND period_start = sqlc.arg(previous_month)::date)
    OR (kind = 'yearly' AND period_start = sqlc.arg(previous_year)::date));

-- name: LockReview :exec
SELECT pg_advisory_xact_lock(hashtextextended(
    'reviews:write:' || sqlc.arg(user_id)::uuid::text || ':' || sqlc.arg(kind)::text || ':' ||
    (sqlc.arg(period_start)::date - DATE '2000-01-01')::text, 0
));

-- Clients recognise a version by updated_at, so it always moves on, also when the clock is behind.
-- name: UpsertReview :one
INSERT INTO reviews (user_id, kind, period_start, content, next_focus, completed_at)
VALUES (
    sqlc.arg(user_id), sqlc.arg(kind), sqlc.arg(period_start), sqlc.arg(content), sqlc.arg(next_focus),
    CASE WHEN sqlc.arg(completed)::boolean THEN statement_timestamp() END
)
ON CONFLICT (user_id, kind, period_start) DO UPDATE SET
    content = CASE WHEN sqlc.arg(set_content)::boolean THEN EXCLUDED.content ELSE reviews.content END,
    next_focus = CASE WHEN sqlc.arg(set_next_focus)::boolean THEN EXCLUDED.next_focus ELSE reviews.next_focus END,
    completed_at = CASE WHEN sqlc.arg(set_completed)::boolean
                    THEN CASE WHEN sqlc.arg(completed)::boolean
                              THEN COALESCE(reviews.completed_at, EXCLUDED.completed_at) END
                    ELSE reviews.completed_at END,
    updated_at = GREATEST(reviews.updated_at + interval '1 microsecond', EXCLUDED.updated_at)
RETURNING id, kind, period_start, content, next_focus, completed_at, updated_at;
