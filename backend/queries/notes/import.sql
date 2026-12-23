-- name: HasData :one
SELECT EXISTS (SELECT 1 FROM notes WHERE user_id = $1);

-- name: RestoreNotes :copyfrom
INSERT INTO notes (
    id, user_id, title, body, frontmatter, created_at, updated_at, archived_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);
