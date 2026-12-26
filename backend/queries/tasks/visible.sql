-- name: ListTaskPlaces :many
SELECT id, area_id, milestone_id, title FROM tasks WHERE user_id = $1;

-- name: ArchiveTask :execrows
UPDATE tasks
SET archived_at = COALESCE(archived_at, statement_timestamp()), updated_at = statement_timestamp()
WHERE user_id = $1 AND id = $2;
