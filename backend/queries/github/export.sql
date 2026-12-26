-- name: ExportRepos :many
SELECT * FROM github_repos
WHERE user_id = sqlc.arg(user_id)
  AND id > COALESCE(sqlc.narg(after_id)::uuid, '00000000-0000-0000-0000-000000000000')
ORDER BY id LIMIT sqlc.arg(max_rows);

-- name: ExportCommitDays :many
SELECT * FROM github_commit_days
WHERE user_id = sqlc.arg(user_id)
  AND (repo_id, day) > (
    COALESCE(sqlc.narg(after_repo_id)::uuid, '00000000-0000-0000-0000-000000000000'),
    COALESCE(sqlc.narg(after_day)::date, '-infinity')
  )
ORDER BY repo_id, day LIMIT sqlc.arg(max_rows);
