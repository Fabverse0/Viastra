-- name: GetTimeZone :one
SELECT time_zone FROM users WHERE id = $1;
