-- name: LockTokens :exec
SELECT pg_advisory_xact_lock(hashtextextended('ai_tokens:' || sqlc.arg(user_id)::uuid::text, 0));

-- name: CountActiveTokens :one
SELECT count(*) FROM ai_tokens
WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > statement_timestamp();

-- name: CreateToken :one
INSERT INTO ai_tokens (user_id, name, token_hash, kinds, without_area, may_propose, expires_at)
VALUES (
    sqlc.arg(user_id), sqlc.arg(name), sqlc.arg(token_hash), sqlc.arg(kinds), sqlc.arg(without_area),
    sqlc.arg(may_propose), statement_timestamp() + sqlc.arg(days)::integer * interval '24 hours'
)
RETURNING *;

-- name: UpdateToken :one
UPDATE ai_tokens
SET name = $3, kinds = $4, without_area = $5, may_propose = $6
WHERE user_id = $1 AND id = $2
RETURNING *;

-- name: ClearTokenAreas :exec
DELETE FROM ai_token_areas WHERE user_id = $1 AND token_id = $2;

-- name: AddTokenAreas :exec
INSERT INTO ai_token_areas (token_id, user_id, area_id)
SELECT sqlc.arg(token_id)::uuid, sqlc.arg(user_id)::uuid, unnest(sqlc.arg(area_ids)::uuid[]);

-- name: LockToken :one
SELECT id FROM ai_tokens
WHERE user_id = $1 AND id = $2
FOR UPDATE;

-- name: GetTokenGrant :one
SELECT sqlc.embed(ai_tokens),
       (revoked_at IS NULL AND expires_at > statement_timestamp())::boolean AS active,
       ARRAY(SELECT area_id FROM ai_token_areas WHERE ai_token_areas.user_id = ai_tokens.user_id
             AND ai_token_areas.token_id = ai_tokens.id ORDER BY area_id)::uuid[] AS area_ids
FROM ai_tokens
WHERE ai_tokens.user_id = $1 AND ai_tokens.id = $2;

-- name: ListTokens :many
-- Those that still work come first.
SELECT sqlc.embed(ai_tokens),
       (revoked_at IS NULL AND expires_at > statement_timestamp())::boolean AS active,
       ARRAY(SELECT area_id FROM ai_token_areas WHERE ai_token_areas.user_id = ai_tokens.user_id AND ai_token_areas.token_id = ai_tokens.id ORDER BY area_id)::uuid[] AS area_ids
FROM ai_tokens
WHERE ai_tokens.user_id = sqlc.arg(user_id)
ORDER BY active DESC, id DESC
LIMIT sqlc.arg(max_rows)::integer;

-- name: RevokeToken :execrows
UPDATE ai_tokens SET revoked_at = COALESCE(revoked_at, statement_timestamp())
WHERE user_id = $1 AND id = $2;

-- name: FindToken :one
-- The only query without a user, because the token is what tells who it is.
SELECT sqlc.embed(ai_tokens),
       ARRAY(SELECT area_id FROM ai_token_areas WHERE ai_token_areas.user_id = ai_tokens.user_id AND ai_token_areas.token_id = ai_tokens.id)::uuid[] AS area_ids
FROM ai_tokens
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > statement_timestamp();

-- name: TouchToken :exec
-- At most once a minute, so that reading does not write every time.
UPDATE ai_tokens SET last_used_at = statement_timestamp()
WHERE user_id = $1 AND id = $2
  AND (last_used_at IS NULL OR last_used_at < statement_timestamp() - interval '1 minute');
