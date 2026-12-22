-- name: ExportAreas :many
SELECT * FROM areas WHERE user_id = $1 ORDER BY id;
