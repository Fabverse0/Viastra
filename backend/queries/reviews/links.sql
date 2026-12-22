-- name: LookUpReviews :many
SELECT id, kind, period_start FROM reviews
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);
