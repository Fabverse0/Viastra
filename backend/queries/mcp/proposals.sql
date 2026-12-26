-- name: CountPendingProposals :one
SELECT count(*) FROM ai_proposals WHERE user_id = $1 AND token_id = $2 AND status = 'pending';

-- name: FindPendingProposal :one
SELECT id FROM ai_proposals
WHERE user_id = $1 AND token_id = $2 AND fingerprint = $3 AND status = 'pending';

-- name: CreateProposal :one
INSERT INTO ai_proposals (user_id, token_id, kind, title, content, area_id, item_date, fingerprint)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id;

-- name: ListProposals :many
SELECT sqlc.embed(p), t.name AS token_name
FROM ai_proposals p
JOIN ai_tokens t ON t.id = p.token_id AND t.user_id = p.user_id
WHERE p.user_id = sqlc.arg(user_id) AND p.status = sqlc.arg(status)
  AND (sqlc.narg(before_id)::uuid IS NULL OR p.id < sqlc.narg(before_id)::uuid)
ORDER BY p.id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: LockProposal :one
SELECT sqlc.embed(p), t.name AS token_name
FROM ai_proposals p
JOIN ai_tokens t ON t.id = p.token_id AND t.user_id = p.user_id
WHERE p.user_id = $1 AND p.id = $2
FOR UPDATE OF p;

-- name: DecideProposal :one
UPDATE ai_proposals
SET status = sqlc.arg(status), result_id = sqlc.narg(result_id), decided_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: UndoProposal :one
UPDATE ai_proposals
SET status = 'undone', undone_at = statement_timestamp()
WHERE user_id = $1 AND id = $2
RETURNING *;
