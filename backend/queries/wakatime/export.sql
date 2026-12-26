-- name: ExportCodingDays :many
SELECT * FROM coding_days
WHERE user_id = sqlc.arg(user_id)
  AND id > COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
ORDER BY id LIMIT sqlc.arg(max_rows);

-- name: ExportCodingTimes :many
SELECT * FROM coding_times
WHERE user_id = sqlc.arg(user_id)
  AND (coding_day_id, project) > (
    COALESCE(sqlc.narg(after_day_id)::uuid, '00000000-0000-0000-0000-000000000000'), sqlc.arg(after_project)::text
  )
ORDER BY coding_day_id, project LIMIT sqlc.arg(max_rows);
