-- name: CreateSession :one
INSERT INTO sessions (token_hash, user_id, tenant_id, csrf_token, created_at, expires_at)
VALUES ($1, $2, $3, $4, NOW(), $5)
RETURNING *;

-- name: GetSessionUser :one
-- Public path (middlewareAuth). The function of migration 029 returns a row
-- only for a live session of an enabled user in a valid tenant.
SELECT * FROM public_session_user(sqlc.arg(token_hash)::bytea);

-- name: RevokeSession :exec
UPDATE sessions
SET revoked_at = NOW()
WHERE token_hash = $1
  AND revoked_at IS NULL;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at < NOW()
   OR revoked_at IS NOT NULL;
