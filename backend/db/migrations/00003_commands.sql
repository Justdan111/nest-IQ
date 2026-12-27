-- +goose Up
CREATE TABLE commands (
    id              uuid        PRIMARY KEY DEFAULT uuidv7(),
    device_id       uuid        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    idempotency_key text        NOT NULL,
    payload         jsonb       NOT NULL,
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'done', 'failed')),
    error           text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    finished_at     timestamptz,
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX commands_device_id_idx ON commands (device_id);
CREATE INDEX commands_pending_idx ON commands (created_at) WHERE status = 'pending';

-- Goes up on every change, so a phone can ignore news older than what it has.
ALTER TABLE devices ADD COLUMN version bigint NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE devices DROP COLUMN version;
DROP TABLE commands;
