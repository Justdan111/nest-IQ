-- name: CreateUser :one
INSERT INTO users (name, email, password_hash)
VALUES ($1, $2, $3)
RETURNING id, name, email;

-- name: GetUserByEmail :one
SELECT id, name, email, password_hash FROM users WHERE lower(email) = lower(@email);

-- name: GetUser :one
SELECT id, name, email FROM users WHERE id = $1;

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4);

-- name: GetRefreshTokenFamily :one
SELECT family_id FROM refresh_tokens WHERE token_hash = $1;

-- name: LockFamily :exec
-- One change to a sign-in at a time, until the transaction ends. Locking only
-- the token row would miss a new token that another request is still saving.
SELECT pg_advisory_xact_lock(hashtextextended((@family_id::uuid)::text, 0));

-- name: GetRefreshToken :one
SELECT id, user_id, family_id, expires_at, used_at, revoked_at
FROM refresh_tokens WHERE token_hash = $1;

-- name: MarkRefreshTokenUsed :exec
UPDATE refresh_tokens SET used_at = now() WHERE id = $1;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens SET revoked_at = now()
WHERE family_id = $1 AND revoked_at IS NULL;

-- name: IsSessionActive :one
SELECT EXISTS (SELECT 1 FROM refresh_tokens WHERE family_id = $1 AND revoked_at IS NULL);
