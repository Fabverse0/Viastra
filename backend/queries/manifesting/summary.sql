-- name: SummarizeFulfilled :many
SELECT id, title, fulfilled_at, count(*) OVER () AS total
FROM wishlist_items
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
  AND fulfilled_at >= sqlc.arg(from_at)::timestamptz
  AND fulfilled_at < sqlc.arg(until_at)::timestamptz
ORDER BY fulfilled_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: CountFulfilled :many
-- Wishes fulfilled between each pair of neighbouring boundaries. Bucket 1 starts
-- at the first boundary.
SELECT width_bucket(fulfilled_at, sqlc.arg(boundaries)::timestamptz[])::integer AS bucket, count(*) AS total
FROM wishlist_items
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL
  AND fulfilled_at >= sqlc.arg(from_at)::timestamptz
  AND fulfilled_at < sqlc.arg(until_at)::timestamptz
GROUP BY 1;
