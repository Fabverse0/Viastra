-- name: HasData :one
-- Every other row belongs to a repository.
SELECT EXISTS (SELECT 1 FROM github_repos WHERE user_id = $1);

-- name: RestoreRepos :copyfrom
INSERT INTO github_repos (
    id, user_id, github_id, full_name, description, language, url, private, pushed_at, portfolio_candidate,
    in_timeline, counted_pushed_at, missing_since, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: RestoreCommitDays :copyfrom
INSERT INTO github_commit_days (repo_id, user_id, day, commits, last_commit_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);
