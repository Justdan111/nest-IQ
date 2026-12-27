-- +goose Up
CREATE TABLE refresh_tokens (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Every token that descends from one sign-in shares a family.
    family_id  uuid        NOT NULL,
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_id_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family_id_idx ON refresh_tokens (family_id);

CREATE TABLE homes (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    name       text        NOT NULL,
    timezone   text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE home_members (
    home_id uuid NOT NULL REFERENCES homes (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role    text NOT NULL CHECK (role IN ('owner', 'member')),
    PRIMARY KEY (home_id, user_id)
);
CREATE INDEX home_members_user_id_idx ON home_members (user_id);

CREATE TABLE connections (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    home_id    uuid        NOT NULL REFERENCES homes (id) ON DELETE CASCADE,
    provider   text        NOT NULL,
    status     text        NOT NULL DEFAULT 'connected',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX connections_home_id_idx ON connections (home_id);

CREATE TABLE devices (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    home_id       uuid        NOT NULL REFERENCES homes (id) ON DELETE CASCADE,
    connection_id uuid        NOT NULL REFERENCES connections (id) ON DELETE CASCADE,
    external_id   text        NOT NULL,
    type          text        NOT NULL,
    name          text        NOT NULL,
    capabilities  jsonb       NOT NULL,
    state         jsonb       NOT NULL,
    online        boolean     NOT NULL DEFAULT true,
    last_seen_at  timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (connection_id, external_id)
);
CREATE INDEX devices_home_id_idx ON devices (home_id);

-- +goose Down
DROP TABLE devices;
DROP TABLE connections;
DROP TABLE home_members;
DROP TABLE homes;
DROP TABLE refresh_tokens;
