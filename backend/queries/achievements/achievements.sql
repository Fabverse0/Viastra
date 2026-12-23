-- name: ListAchievements :many
SELECT * FROM achievements
WHERE user_id = sqlc.arg(user_id) AND withdrawn_at IS NULL
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND achieved_on BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
  AND (sqlc.narg(area_id)::uuid IS NULL OR area_id = sqlc.narg(area_id))
  AND (sqlc.narg(source)::text IS NULL OR source = sqlc.narg(source))
  AND (sqlc.narg(in_cv)::boolean IS NULL OR in_cv = sqlc.narg(in_cv))
  AND (sqlc.narg(in_portfolio)::boolean IS NULL OR in_portfolio = sqlc.narg(in_portfolio))
  AND (sqlc.narg(posted)::boolean IS NULL OR (linkedin_posted_on IS NOT NULL) = sqlc.narg(posted))
  AND (achieved_on, id) < (sqlc.arg(before_date)::date, sqlc.arg(before_id)::uuid)
ORDER BY achieved_on DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: GetAchievement :one
SELECT * FROM achievements WHERE user_id = $1 AND id = $2 AND withdrawn_at IS NULL;

-- name: CreateAchievement :one
INSERT INTO achievements (user_id, source, area_id, title, description, achieved_on, evidence,
                          in_cv, in_portfolio, linkedin_posted_on)
VALUES (sqlc.arg(user_id), 'manual', sqlc.narg(area_id), sqlc.arg(title), sqlc.arg(description), sqlc.arg(achieved_on),
        COALESCE(sqlc.narg(evidence)::jsonb, '[]'), sqlc.arg(in_cv), sqlc.arg(in_portfolio), sqlc.narg(linkedin_posted_on))
RETURNING *;

-- name: UpdateAchievement :one
-- A null argument keeps the stored value. Every column on the right of SET is the
-- old value, so sending the stored value again does not count as an edit.
UPDATE achievements
SET title = COALESCE(sqlc.narg(title)::text, title),
    title_edited = title_edited OR title <> COALESCE(sqlc.narg(title)::text, title),
    description = COALESCE(sqlc.narg(description)::text, description),
    achieved_on = COALESCE(sqlc.narg(achieved_on)::date, achieved_on),
    date_edited = date_edited OR achieved_on <> COALESCE(sqlc.narg(achieved_on)::date, achieved_on),
    area_id = CASE WHEN sqlc.arg(set_area)::boolean THEN sqlc.narg(area_id)::uuid ELSE area_id END,
    area_edited = area_edited OR (sqlc.arg(set_area)::boolean AND area_id IS DISTINCT FROM sqlc.narg(area_id)::uuid),
    evidence = COALESCE(sqlc.narg(evidence)::jsonb, evidence),
    in_cv = COALESCE(sqlc.narg(in_cv)::boolean, in_cv),
    in_portfolio = COALESCE(sqlc.narg(in_portfolio)::boolean, in_portfolio),
    linkedin_posted_on = CASE WHEN sqlc.arg(set_linkedin_posted_on)::boolean
                              THEN sqlc.narg(linkedin_posted_on)::date ELSE linkedin_posted_on END,
    archived_at = CASE sqlc.narg(archived)::boolean
                      WHEN true THEN COALESCE(archived_at, statement_timestamp())
                      WHEN false THEN NULL
                      ELSE archived_at
                  END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id) AND withdrawn_at IS NULL
RETURNING *;

-- name: RecordAchievement :exec
-- Brings back a withdrawn achievement, or follows a change of its origin. The date
-- only moves when the origin was completed again.
INSERT INTO achievements (user_id, source, goal_id, milestone_id, area_id, title, achieved_on)
VALUES (sqlc.arg(user_id), 'auto', sqlc.arg(goal_id), sqlc.narg(milestone_id), sqlc.arg(area_id), sqlc.arg(title), sqlc.arg(achieved_on))
ON CONFLICT (user_id, goal_id, milestone_id) WHERE source = 'auto' DO UPDATE
SET title = CASE WHEN achievements.title_edited THEN achievements.title ELSE excluded.title END,
    area_id = CASE WHEN achievements.area_edited THEN achievements.area_id ELSE excluded.area_id END,
    achieved_on = CASE WHEN achievements.date_edited OR achievements.withdrawn_at IS NULL
                       THEN achievements.achieved_on ELSE excluded.achieved_on END,
    withdrawn_at = NULL,
    updated_at = statement_timestamp()
WHERE achievements.withdrawn_at IS NOT NULL
   OR (NOT achievements.title_edited AND achievements.title <> excluded.title)
   OR (NOT achievements.area_edited AND achievements.area_id IS DISTINCT FROM excluded.area_id);

-- name: WithdrawAchievement :exec
UPDATE achievements
SET withdrawn_at = statement_timestamp(), updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND source = 'auto' AND goal_id = sqlc.arg(goal_id)
  AND milestone_id IS NOT DISTINCT FROM sqlc.narg(milestone_id)::uuid AND withdrawn_at IS NULL;

-- name: SummarizePeriod :many
SELECT id, title, achieved_on, (source = 'manual')::boolean AS manual,
       count(*) OVER () AS total,
       count(*) FILTER (WHERE source = 'manual') OVER () AS manual_total
FROM achievements
WHERE user_id = sqlc.arg(user_id) AND withdrawn_at IS NULL AND archived_at IS NULL
  AND achieved_on BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY achieved_on DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: CountByMonth :many
SELECT EXTRACT(MONTH FROM achieved_on)::integer AS month, count(*) AS total
FROM achievements
WHERE user_id = sqlc.arg(user_id) AND withdrawn_at IS NULL AND archived_at IS NULL
  AND achieved_on BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
GROUP BY 1;
