-- +goose Up
CREATE TABLE admin_mcp_oauth_clients (
    issuer TEXT NOT NULL,
    resource TEXT NOT NULL,
    client_id TEXT NOT NULL CHECK (client_id <> ''),
    redirect_uris TEXT[] NOT NULL CHECK (cardinality(redirect_uris) = 1),
    grant_types TEXT[] NOT NULL,
    scopes TEXT[] NOT NULL,
    last_registered_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    claimed_at TIMESTAMPTZ,
    PRIMARY KEY (issuer, resource, client_id)
);

CREATE TABLE admin_mcp_oauth_credentials (
    issuer TEXT NOT NULL,
    resource TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('code', 'pkce', 'access', 'refresh')),
    signature_hash BYTEA NOT NULL CHECK (octet_length(signature_hash) = 32),
    request_id UUID NOT NULL,
    client_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    inactive BOOLEAN NOT NULL DEFAULT FALSE,
    request_snapshot JSONB NOT NULL,
    PRIMARY KEY (issuer, resource, kind, signature_hash)
);

CREATE INDEX admin_mcp_oauth_credentials_request_idx
    ON admin_mcp_oauth_credentials (issuer, resource, request_id, kind);

CREATE UNIQUE INDEX admin_mcp_oauth_active_refresh_idx
    ON admin_mcp_oauth_credentials (issuer, resource, request_id)
    WHERE kind = 'refresh' AND inactive = FALSE;

CREATE INDEX admin_mcp_oauth_credentials_expiry_idx
    ON admin_mcp_oauth_credentials (issuer, resource, expires_at);

CREATE INDEX admin_mcp_oauth_credentials_live_client_idx
    ON admin_mcp_oauth_credentials (issuer, resource, client_id, expires_at)
    WHERE inactive = FALSE;

-- +goose Down
DROP TABLE admin_mcp_oauth_credentials;
DROP TABLE admin_mcp_oauth_clients;
