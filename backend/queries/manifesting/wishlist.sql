-- name: ListWishlistItems :many
-- Open wishes come first, then the latest fulfilled ones.
SELECT * FROM wishlist_items
WHERE user_id = sqlc.arg(user_id) AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (sqlc.narg(fulfilled)::boolean IS NULL OR (fulfilled_at IS NOT NULL) = sqlc.narg(fulfilled))
ORDER BY fulfilled_at DESC NULLS FIRST, id DESC;

-- name: GetWishlistItem :one
SELECT * FROM wishlist_items WHERE user_id = $1 AND id = $2;

-- name: CreateWishlistItem :one
INSERT INTO wishlist_items (user_id, title, description, url, estimated_price, reward_goal_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateWishlistItem :one
-- A null argument keeps the stored value.
UPDATE wishlist_items
SET title = COALESCE(sqlc.narg(title)::text, title),
    description = COALESCE(sqlc.narg(description)::text, description),
    url = CASE WHEN sqlc.arg(set_url)::boolean THEN sqlc.narg(url)::text ELSE url END,
    estimated_price = CASE WHEN sqlc.arg(set_estimated_price)::boolean
                           THEN sqlc.narg(estimated_price)::numeric ELSE estimated_price END,
    reward_goal_id = CASE WHEN sqlc.arg(set_reward_goal)::boolean
                          THEN sqlc.narg(reward_goal_id)::uuid ELSE reward_goal_id END,
    fulfilled_at = CASE sqlc.narg(fulfilled)::boolean
                       WHEN true THEN COALESCE(fulfilled_at, statement_timestamp())
                       WHEN false THEN NULL
                       ELSE fulfilled_at
                   END,
    archived_at = CASE sqlc.narg(archived)::boolean
                      WHEN true THEN COALESCE(archived_at, statement_timestamp())
                      WHEN false THEN NULL
                      ELSE archived_at
                  END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: SetPromotedGoal :one
UPDATE wishlist_items
SET promoted_goal_id = sqlc.arg(goal_id)::uuid, updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id) AND promoted_goal_id IS NULL
RETURNING *;
