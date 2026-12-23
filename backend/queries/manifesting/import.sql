-- name: HasData :one
SELECT (EXISTS (SELECT 1 FROM affirmations WHERE affirmations.user_id = $1) OR
       EXISTS (SELECT 1 FROM vision_items WHERE vision_items.user_id = $1) OR
       EXISTS (SELECT 1 FROM wishlist_items WHERE wishlist_items.user_id = $1))::boolean AS has_data;

-- name: RestoreAffirmations :copyfrom
INSERT INTO affirmations (
    id, user_id, content, last_shown_at, created_at, updated_at, archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: RestoreVisionItems :copyfrom
INSERT INTO vision_items (
    id, user_id, area_id, title, description, image_url, position, created_at, updated_at,
    archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: RestoreWishlistItems :copyfrom
INSERT INTO wishlist_items (
    id, user_id, title, description, url, estimated_price, reward_goal_id, promoted_goal_id,
    fulfilled_at, created_at, updated_at, archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);
