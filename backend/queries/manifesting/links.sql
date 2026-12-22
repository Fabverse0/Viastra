-- name: LookUpVisionItems :many
SELECT id, title, (archived_at IS NOT NULL)::boolean AS archived
FROM vision_items
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LookUpWishlistItems :many
SELECT id, title, (archived_at IS NOT NULL)::boolean AS archived
FROM wishlist_items
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[]);
