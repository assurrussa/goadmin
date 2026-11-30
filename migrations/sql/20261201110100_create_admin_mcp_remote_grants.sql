-- +goose Up
CREATE TABLE admin_mcp_remote_grants (
    id UUID PRIMARY KEY,
    issuer TEXT NOT NULL CHECK (octet_length(issuer) BETWEEN 1 AND 2048),
    resource TEXT NOT NULL CHECK (octet_length(resource) BETWEEN 1 AND 2048),
    client_id TEXT NOT NULL CHECK (octet_length(client_id) BETWEEN 1 AND 1024),
    actor_admin_id BIGINT NOT NULL CHECK (actor_admin_id > 0),
    actor_subject_id UUID NOT NULL,
    operations JSONB NOT NULL CHECK (jsonb_typeof(operations) = 'array' AND jsonb_array_length(operations) BETWEEN 1 AND 64),
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > created_at AND expires_at <= created_at + INTERVAL '8 hours'),
    revoked_at TIMESTAMPTZ
);

CREATE INDEX admin_mcp_remote_grants_active_owner_idx
    ON admin_mcp_remote_grants (actor_admin_id, actor_subject_id, expires_at)
    WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE admin_mcp_remote_grants;
