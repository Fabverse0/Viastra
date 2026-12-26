-- name: ListAchievementPlaces :many
-- Without those whose goal or milestone is open again.
SELECT id, area_id, goal_id, title FROM achievements WHERE user_id = $1 AND withdrawn_at IS NULL;

-- name: ListAchievementsAmong :many
SELECT id, title, achieved_on, count(*) OVER () AS total
FROM achievements
WHERE user_id = sqlc.arg(user_id) AND archived_at IS NULL AND withdrawn_at IS NULL
  AND id = ANY(sqlc.arg(ids)::uuid[])
  AND achieved_on BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY achieved_on DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: ArchiveAchievement :execrows
UPDATE achievements
SET archived_at = COALESCE(archived_at, statement_timestamp()), updated_at = statement_timestamp()
WHERE user_id = $1 AND id = $2;
