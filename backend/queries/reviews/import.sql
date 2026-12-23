-- name: HasData :one
SELECT EXISTS (SELECT 1 FROM reviews WHERE user_id = $1);

-- name: RestoreReviews :copyfrom
INSERT INTO reviews (
    id, user_id, kind, period_start, content, next_focus, completed_at, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
