-- name: CreateHome :one
INSERT INTO homes (name, timezone) VALUES ($1, $2) RETURNING id;

-- name: AddHomeMember :exec
INSERT INTO home_members (home_id, user_id, role) VALUES ($1, $2, $3);

-- name: CreateConnection :one
INSERT INTO connections (home_id, provider) VALUES ($1, $2) RETURNING id;

-- name: CreateDevice :exec
INSERT INTO devices (home_id, connection_id, external_id, type, name, capabilities, state)
VALUES ($1, $2, $3, $4, $5, $6, $7);
