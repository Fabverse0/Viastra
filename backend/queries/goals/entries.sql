-- name: TargetProgress :many
SELECT g.id AS goal_id,
       trim_scale(COALESCE(sum(e.value), 0))::numeric AS current_value,
       LEAST(100, div(100 * COALESCE(sum(e.value), 0), g.target_value))::integer AS progress
FROM goals g
LEFT JOIN goal_progress_entries e
    ON e.user_id = g.user_id AND e.goal_id = g.id AND e.archived_at IS NULL
WHERE g.user_id = sqlc.arg(user_id) AND g.id = ANY(sqlc.arg(goal_ids)::uuid[])
  AND g.progress_type = 'target'
GROUP BY g.id;

-- name: ListEntries :many
SELECT * FROM goal_progress_entries
WHERE user_id = sqlc.arg(user_id) AND goal_id = sqlc.arg(goal_id)
  AND (archived_at IS NOT NULL) = sqlc.arg(archived)::boolean
  AND (entry_date, id) < (sqlc.arg(before_date)::date, sqlc.arg(before_id)::uuid)
ORDER BY entry_date DESC, id DESC
LIMIT sqlc.arg(max_rows);

-- name: GetEntry :one
SELECT * FROM goal_progress_entries WHERE user_id = $1 AND id = $2;

-- name: CreateEntry :one
INSERT INTO goal_progress_entries (user_id, goal_id, value, note, entry_date)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateEntry :one
UPDATE goal_progress_entries
SET value = COALESCE(sqlc.narg(value)::numeric, value),
    note = COALESCE(sqlc.narg(note)::text, note),
    entry_date = COALESCE(sqlc.narg(entry_date)::date, entry_date),
    archived_at = CASE sqlc.narg(archived)::boolean
        WHEN true THEN COALESCE(archived_at, statement_timestamp())
        WHEN false THEN NULL
        ELSE archived_at
    END,
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: LastEntryTimes :many
SELECT goal_id, max(created_at)::timestamptz AS last_added_at
FROM goal_progress_entries
WHERE user_id = sqlc.arg(user_id) AND goal_id = ANY(sqlc.arg(goal_ids)::uuid[]) AND archived_at IS NULL
GROUP BY goal_id;
