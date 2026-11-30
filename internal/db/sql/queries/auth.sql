-- name: CreateMFAChallenge :one
INSERT INTO mfa_challenges (token_hash, tenant_id, user_id, purpose, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetMFAChallenge :one
-- Public path (MFA login step two). It runs without a tenant context, so it
-- goes through the SECURITY DEFINER function of migration 029.
SELECT * FROM public_mfa_challenge(sqlc.arg(token_hash)::bytea);

-- name: IncrementMFAChallengeAttempts :one
UPDATE mfa_challenges
SET attempts = attempts + 1
WHERE token_hash = $1
RETURNING attempts;

-- name: ConsumeMFAChallenge :one
UPDATE mfa_challenges
SET consumed_at = clock_timestamp()
WHERE token_hash = $1
  AND consumed_at IS NULL
RETURNING token_hash;

-- name: DeleteRecoveryCodes :exec
DELETE FROM user_recovery_codes
WHERE tenant_id = $1
  AND user_id = $2;

-- name: CreateRecoveryCode :exec
INSERT INTO user_recovery_codes (tenant_id, user_id, code_hash)
VALUES ($1, $2, $3);

-- name: ConsumeRecoveryCode :one
UPDATE user_recovery_codes
SET used_at = clock_timestamp()
WHERE tenant_id = $1
  AND user_id = $2
  AND code_hash = $3
  AND used_at IS NULL
RETURNING *;

-- name: SetUserMFASecret :one
UPDATE users
SET mfa_secret_enc = $3,
    mfa_secret_key_version = $4,
    mfa_enabled = FALSE,
    mfa_enrolled_at = NULL,
    updated_at = clock_timestamp()
WHERE id = $1
  AND tenant_id = $2
RETURNING *;

-- name: EnableUserMFA :one
UPDATE users
SET mfa_secret_enc = $3,
    mfa_secret_key_version = $4,
    mfa_enabled = TRUE,
    mfa_enrolled_at = clock_timestamp(),
    updated_at = clock_timestamp()
WHERE id = $1
  AND tenant_id = $2
RETURNING *;

-- name: DisableUserMFA :one
UPDATE users
SET mfa_secret_enc = NULL,
    mfa_secret_key_version = NULL,
    mfa_enabled = FALSE,
    mfa_enrolled_at = NULL,
    updated_at = clock_timestamp()
WHERE id = $1
  AND tenant_id = $2
RETURNING *;

-- name: DisableUser :one
UPDATE users
SET disabled_at = clock_timestamp(),
    updated_at = clock_timestamp()
WHERE id = $1
  AND tenant_id = $2
RETURNING *;

-- name: EnableUser :one
UPDATE users
SET disabled_at = NULL,
    updated_at = clock_timestamp()
WHERE id = $1
  AND tenant_id = $2
RETURNING *;

-- name: RevokeAllUserSessions :exec
UPDATE sessions
SET revoked_at = clock_timestamp()
WHERE user_id = $1
  AND tenant_id = $2
  AND revoked_at IS NULL;

-- name: UpdateUserPassword :one
UPDATE users
SET hashed_password = $3,
    updated_at = clock_timestamp()
WHERE id = $1
  AND tenant_id = $2
RETURNING *;

-- name: DeleteUnusedPasswordResetTokens :exec
DELETE FROM password_reset_tokens
WHERE tenant_id = $1
  AND user_id = $2
  AND used_at IS NULL;

-- name: CreatePasswordResetToken :one
INSERT INTO password_reset_tokens (token_hash, tenant_id, user_id, expires_at, issued_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetPasswordResetToken :one
-- Public path (password reset confirmation). It runs without a tenant context,
-- so it goes through the SECURITY DEFINER function of migration 029.
SELECT * FROM public_password_reset_token(sqlc.arg(token_hash)::bytea);

-- name: ConsumePasswordResetToken :one
UPDATE password_reset_tokens
SET used_at = clock_timestamp()
WHERE token_hash = $1
  AND used_at IS NULL
RETURNING token_hash;

-- name: PurgeExpiredAuthRows :many
SELECT (p).tenant_id::uuid AS tenant_id, (p).deleted_count::bigint AS deleted_count
FROM purge_expired_auth_rows() AS p;
