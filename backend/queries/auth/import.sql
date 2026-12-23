-- name: LockUser :exec
-- Every row of a user refers to this one, and adding such a row needs a lock that
-- waits for this lock.
SELECT id FROM users WHERE id = $1 FOR UPDATE;

-- name: KeepUser :exec
-- The lock that adding a row of the user takes as well.
SELECT id FROM users WHERE id = $1 FOR KEY SHARE;
