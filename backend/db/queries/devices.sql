-- Queries that act for a user join home_members, so another home's device
-- looks exactly like one that does not exist.

-- name: ListDevices :many
SELECT d.id, d.home_id, d.type, d.name, d.capabilities, d.options, d.state, d.online, d.version
FROM devices d JOIN home_members m ON m.home_id = d.home_id
WHERE d.home_id = @home_id AND m.user_id = @user_id
ORDER BY d.id;

-- name: GetDeviceForUser :one
SELECT d.id, d.home_id, d.connection_id, d.external_id, d.capabilities, d.options, c.provider
FROM devices d
JOIN home_members m ON m.home_id = d.home_id
JOIN connections c ON c.id = d.connection_id
WHERE d.id = @device_id AND m.user_id = @user_id;

-- name: LockDeviceByExternalID :one
SELECT id, home_id, online FROM devices
WHERE connection_id = @connection_id AND external_id = @external_id
FOR UPDATE;

-- name: UpdateDeviceState :one
-- || merges: keys in the patch replace those in the state, others stay.
UPDATE devices
SET state = state || @patch::jsonb, online = @online, version = version + 1, last_seen_at = now()
WHERE id = @id
RETURNING state, version;

-- name: CreateCommand :one
-- Returns no row when this user already used this key.
INSERT INTO commands (device_id, user_id, idempotency_key, payload)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, idempotency_key) DO NOTHING
RETURNING id, created_at;

-- name: GetCommandByKey :one
SELECT id, device_id, payload, status, error FROM commands
WHERE user_id = $1 AND idempotency_key = $2;

-- name: FinishCommand :exec
UPDATE commands SET status = @status, error = @error, finished_at = now()
WHERE id = @id AND status = 'pending';

-- name: FailCommandsBefore :execrows
UPDATE commands SET status = 'failed', error = 'interrupted', finished_at = now()
WHERE status = 'pending' AND created_at < @before;
