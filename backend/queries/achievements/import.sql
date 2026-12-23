-- name: HasData :one
SELECT EXISTS (SELECT 1 FROM achievements WHERE user_id = $1);

-- name: RestoreAchievements :copyfrom
INSERT INTO achievements (
    id, user_id, source, goal_id, milestone_id, area_id, title, description, achieved_on, evidence,
    in_cv, in_portfolio, linkedin_posted_on, title_edited, area_edited, date_edited, withdrawn_at,
    created_at, updated_at, archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20);

-- name: NewIDs :many
SELECT uuidv7()::uuid AS id FROM generate_series(1, sqlc.arg(count)::integer);
