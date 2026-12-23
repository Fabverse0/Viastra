-- name: HasData :one
SELECT EXISTS (SELECT 1 FROM daily_logs WHERE user_id = $1);

-- name: RestoreLogs :copyfrom
INSERT INTO daily_logs (
    id, user_id, log_date, mood, mood_tags, note, gratitude, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
