-- name: HasData :one
-- Every other row belongs to a day.
SELECT EXISTS (SELECT 1 FROM coding_days WHERE user_id = $1);

-- name: RestoreCodingDays :copyfrom
INSERT INTO coding_days (id, user_id, day, last_active_at, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6);

-- name: RestoreCodingTimes :copyfrom
INSERT INTO coding_times (coding_day_id, user_id, project, seconds) VALUES ($1, $2, $3, $4);
