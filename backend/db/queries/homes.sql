-- name: CreateHome :one
INSERT INTO homes (name, timezone) VALUES ($1, $2) RETURNING id;

-- name: AddHomeMember :exec
INSERT INTO home_members (home_id, user_id, role) VALUES ($1, $2, $3);

-- name: CreateConnection :one
INSERT INTO connections (home_id, provider) VALUES ($1, $2) RETURNING id;

-- name: CreateDevice :exec
INSERT INTO devices (home_id, connection_id, external_id, type, name, capabilities, options, state)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: HasConnection :one
SELECT EXISTS (SELECT 1 FROM connections WHERE home_id = @home_id AND provider = @provider);

-- name: ListRealConnections :many
-- Simulated devices never change by themselves, so nobody needs to listen.
SELECT id, provider FROM connections WHERE provider <> 'sim';

-- name: ListHomes :many
SELECT h.id, h.name, h.timezone, m.role
FROM homes h JOIN home_members m ON m.home_id = h.id
WHERE m.user_id = @user_id
ORDER BY h.id;

-- name: IsHomeMember :one
SELECT EXISTS (SELECT 1 FROM home_members WHERE home_id = @home_id AND user_id = @user_id);

-- name: ListHomeMemberIDs :many
SELECT user_id FROM home_members WHERE home_id = $1;
