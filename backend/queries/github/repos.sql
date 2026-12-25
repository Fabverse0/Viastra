-- name: ListRepos :many
SELECT * FROM github_repos WHERE user_id = $1 ORDER BY pushed_at DESC NULLS LAST, id;

-- name: GetRepoForUpdate :one
SELECT * FROM github_repos WHERE id = $1 AND user_id = $2 FOR UPDATE;

-- name: UpsertRepo :batchexec
-- Leaves the choices of the user alone, and a row without any change untouched.
INSERT INTO github_repos (user_id, github_id, full_name, description, language, url, private, pushed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id, github_id) DO UPDATE SET
    full_name = excluded.full_name,
    description = excluded.description,
    language = excluded.language,
    url = excluded.url,
    private = excluded.private,
    pushed_at = excluded.pushed_at,
    missing_since = NULL,
    updated_at = statement_timestamp()
WHERE (github_repos.full_name, github_repos.description, github_repos.language, github_repos.url,
       github_repos.private, github_repos.pushed_at, github_repos.missing_since)
      IS DISTINCT FROM
      (excluded.full_name, excluded.description, excluded.language, excluded.url,
       excluded.private, excluded.pushed_at, NULL::timestamptz);

-- name: MarkMissingRepos :execrows
UPDATE github_repos SET missing_since = statement_timestamp(), updated_at = statement_timestamp()
WHERE user_id = $1 AND missing_since IS NULL AND github_id <> ALL(sqlc.arg(listed)::bigint[]);

-- name: ListReposToCount :many
-- Those with a push that has not been counted yet.
SELECT * FROM github_repos
WHERE user_id = $1
  AND missing_since IS NULL
  AND COALESCE(in_timeline, NOT private)
  AND pushed_at IS NOT NULL
  AND counted_pushed_at IS DISTINCT FROM pushed_at
ORDER BY pushed_at DESC, id;

-- name: SetCounted :exec
UPDATE github_repos SET counted_pushed_at = $3 WHERE id = $1 AND user_id = $2;

-- name: UpdateRepo :one
UPDATE github_repos
SET portfolio_candidate = sqlc.arg(portfolio_candidate),
    in_timeline = sqlc.narg(in_timeline),
    counted_pushed_at = sqlc.narg(counted_pushed_at),
    updated_at = statement_timestamp()
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)
RETURNING *;

-- name: ListCommitDays :many
SELECT * FROM github_commit_days
WHERE repo_id = $1 AND user_id = $2 AND day >= sqlc.arg(from_day) ORDER BY day;

-- name: UpsertCommitDay :batchexec
INSERT INTO github_commit_days (repo_id, user_id, day, commits, last_commit_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (repo_id, day) DO UPDATE SET
    commits = excluded.commits, last_commit_at = excluded.last_commit_at, updated_at = statement_timestamp();
