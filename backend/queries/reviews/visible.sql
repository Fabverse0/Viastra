-- name: ListReviewTextFields :many
SELECT id, CASE WHEN strpos(content, '[[') > 0 THEN content ELSE '' END AS content, next_focus FROM reviews WHERE user_id = $1;

-- name: ListReviewTextsAmong :many
-- Only the start of each text. The lengths tell whether something was cut off.
SELECT id, kind, period_start, left(content, sqlc.arg(max_chars)::integer)::text AS content, left(next_focus, sqlc.arg(max_chars)::integer)::text AS next_focus,
       (length(content) > sqlc.arg(max_chars)::integer OR length(next_focus) > sqlc.arg(max_chars)::integer)::boolean AS truncated
FROM reviews
WHERE user_id = sqlc.arg(user_id) AND id = ANY(sqlc.arg(ids)::uuid[])
  AND period_start BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
  AND (content <> '' OR next_focus <> '')
ORDER BY period_start, kind
LIMIT sqlc.arg(max_rows)::integer;
