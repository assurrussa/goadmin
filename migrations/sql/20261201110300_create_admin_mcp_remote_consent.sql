-- +goose Up
CREATE TABLE admin_mcp_remote_consent (
    id UUID PRIMARY KEY,
    actor_admin_id BIGINT NOT NULL CHECK (actor_admin_id > 0),
    actor_subject_id UUID NOT NULL,
    session_digest BYTEA NOT NULL CHECK (octet_length(session_digest) = 32),
    request_digest BYTEA NOT NULL CHECK (octet_length(request_digest) = 32),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (clock_timestamp() + INTERVAL '3 minutes')
);

CREATE INDEX admin_mcp_remote_consent_expiry_idx ON admin_mcp_remote_consent (expires_at);

-- +goose Down
DROP TABLE admin_mcp_remote_consent;
