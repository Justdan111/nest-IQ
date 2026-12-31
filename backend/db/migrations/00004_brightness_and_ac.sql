-- +goose Up
-- Choices a device offers, for example {"mode": ["cool", "fan"]}.
ALTER TABLE devices ADD COLUMN options jsonb NOT NULL DEFAULT '{}';

-- Accounts made before this get the same simulated devices as new ones.
UPDATE devices d
SET capabilities = '["power", "brightness"]', state = '{"brightness": 100}' || d.state, version = d.version + 1
FROM connections c
WHERE c.id = d.connection_id AND c.provider = 'sim' AND d.external_id = 'light-1';

INSERT INTO devices (home_id, connection_id, external_id, type, name, capabilities, options, state)
SELECT home_id, id, 'ac-1', 'ac', 'Air conditioner', '["power", "target_temp", "mode"]',
       '{"mode": ["cool", "fan", "auto"]}', '{"power": false, "target_temp": 24, "mode": "cool"}'
FROM connections WHERE provider = 'sim';

-- +goose Down
DELETE FROM devices d USING connections c
WHERE c.id = d.connection_id AND c.provider = 'sim' AND d.external_id = 'ac-1';
UPDATE devices d SET capabilities = '["power"]', state = d.state - 'brightness'
FROM connections c
WHERE c.id = d.connection_id AND c.provider = 'sim' AND d.external_id = 'light-1';
ALTER TABLE devices DROP COLUMN options;
