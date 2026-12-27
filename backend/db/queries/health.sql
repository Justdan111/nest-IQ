-- name: CheckSchema :one
-- Fails if the database is unreachable or the migrations have not run.
SELECT EXISTS (SELECT 1 FROM users) AS has_users;
