-- name: ListRepos :many
SELECT sqlc.embed(repo), (counts.refused_at IS NOT NULL)::boolean AS refused
FROM github_repos AS repo LEFT JOIN github_counts AS counts ON counts.repo_id = repo.id
WHERE repo.user_id = $1
ORDER BY repo.pushed_at DESC NULLS LAST, repo.id;

-- name: ListReposForUpdate :many
SELECT * FROM github_repos WHERE user_id = $1 ORDER BY id FOR UPDATE;

-- name: GetRepoForUpdate :one
SELECT * FROM github_repos WHERE id = $1 AND user_id = $2 FOR UPDATE;

-- name: UpsertRepo :batchexec
-- Leaves the choices of the user alone, and a row without any change untouched.
INSERT INTO github_repos (user_id, github_id, full_name, description, language, url, private, fork, pushed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (user_id, github_id) DO UPDATE SET
    full_name = excluded.full_name,
    description = excluded.description,
    language = excluded.language,
    url = excluded.url,
    private = excluded.private,
    fork = excluded.fork,
    pushed_at = excluded.pushed_at,
    missing_since = NULL,
    updated_at = clock_timestamp()
WHERE (github_repos.full_name, github_repos.description, github_repos.language, github_repos.url,
       github_repos.private, github_repos.fork, github_repos.pushed_at, github_repos.missing_since)
      IS DISTINCT FROM
      (excluded.full_name, excluded.description, excluded.language, excluded.url,
       excluded.private, excluded.fork, excluded.pushed_at, NULL::timestamptz);

-- name: MarkMissingRepos :execrows
UPDATE github_repos SET missing_since = statement_timestamp(), updated_at = clock_timestamp()
WHERE user_id = $1 AND missing_since IS NULL AND github_id <> ALL(sqlc.arg(listed)::bigint[]);

-- name: ListReposToCount :many
-- Those with a push that has not been counted yet, or not in this time zone.
SELECT sqlc.embed(repo)
FROM github_repos AS repo LEFT JOIN github_counts AS counts ON counts.repo_id = repo.id
WHERE repo.user_id = sqlc.arg(user_id)
  AND repo.missing_since IS NULL
  AND COALESCE(repo.in_timeline, NOT repo.private AND NOT repo.fork)
  AND repo.pushed_at IS NOT NULL
  AND (counts.pushed_at IS DISTINCT FROM repo.pushed_at OR counts.time_zone IS DISTINCT FROM sqlc.arg(time_zone)::text)
  AND (counts.retry_at IS NULL OR counts.retry_at <= sqlc.arg(now))
ORDER BY repo.pushed_at DESC, repo.id;

-- name: HasRefusedRepos :one
SELECT EXISTS (
    SELECT 1 FROM github_repos AS repo JOIN github_counts AS counts ON counts.repo_id = repo.id
    WHERE repo.user_id = $1 AND repo.missing_since IS NULL AND counts.refused_at IS NOT NULL
      AND COALESCE(repo.in_timeline, NOT repo.private AND NOT repo.fork)
);

-- name: SetCounted :exec
INSERT INTO github_counts (repo_id, user_id, pushed_at, time_zone) VALUES ($1, $2, $3, $4)
ON CONFLICT (repo_id) DO UPDATE SET
    pushed_at = excluded.pushed_at, time_zone = excluded.time_zone, retry_at = NULL, refused_at = NULL;

-- name: PostponeCount :exec
INSERT INTO github_counts (repo_id, user_id, retry_at, refused_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (repo_id) DO UPDATE SET
    retry_at = excluded.retry_at, refused_at = COALESCE(github_counts.refused_at, excluded.refused_at);

-- name: ForgetCount :exec
DELETE FROM github_counts WHERE repo_id = $1 AND user_id = $2;

-- name: UpdateRepo :one
UPDATE github_repos
SET portfolio_candidate = sqlc.arg(portfolio_candidate),
    in_timeline = sqlc.narg(in_timeline),
    updated_at = statement_timestamp()
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)
RETURNING *;

-- name: ListCommitDays :many
SELECT * FROM github_commit_days
WHERE repo_id = $1 AND user_id = $2 AND day >= sqlc.arg(from_day) ORDER BY day;

-- name: ListAllCommitDays :many
SELECT * FROM github_commit_days WHERE user_id = $1 AND repo_id = ANY(sqlc.arg(repo_ids)::uuid[]) ORDER BY repo_id, day;

-- name: UpsertCommitDay :batchexec
INSERT INTO github_commit_days (repo_id, user_id, day, commits, last_commit_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (repo_id, day) DO UPDATE SET
    commits = excluded.commits, last_commit_at = excluded.last_commit_at, updated_at = statement_timestamp();

-- name: IsRefused :one
SELECT EXISTS (SELECT 1 FROM github_counts WHERE repo_id = $1 AND user_id = $2 AND refused_at IS NOT NULL);

-- name: RetryCounts :exec
-- A new token may be able to do what the last one was not.
UPDATE github_counts SET retry_at = NULL, refused_at = NULL WHERE user_id = $1;
