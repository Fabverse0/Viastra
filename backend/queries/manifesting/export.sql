-- name: ExportAffirmations :many
SELECT * FROM affirmations WHERE user_id = $1 ORDER BY id;

-- name: ExportVisionItems :many
-- One page. The argument is the last ID of the previous page, or null.
SELECT * FROM vision_items
WHERE user_id = sqlc.arg(user_id)
  AND id > COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: ExportWishlistItems :many
SELECT * FROM wishlist_items
WHERE user_id = sqlc.arg(user_id)
  AND id > COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
ORDER BY id
LIMIT sqlc.arg(max_rows);
