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

-- name: LockRefreshToken :one
-- FOR UPDATE makes a second refresh with the same token wait for the first.
SELECT id, user_id, family_id, expires_at, used_at, revoked_at
FROM refresh_tokens WHERE token_hash = $1
FOR UPDATE;

-- name: MarkRefreshTokenUsed :exec
UPDATE refresh_tokens SET used_at = now() WHERE id = $1;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens SET revoked_at = now()
WHERE family_id = $1 AND revoked_at IS NULL;

-- name: RevokeFamilyByToken :exec
UPDATE refresh_tokens SET revoked_at = now()
WHERE revoked_at IS NULL
  AND family_id = (SELECT t.family_id FROM refresh_tokens t WHERE t.token_hash = $1);
