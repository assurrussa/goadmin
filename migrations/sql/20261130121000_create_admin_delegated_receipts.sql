-- +goose Up
CREATE TABLE admin_delegated_receipts (
    namespace TEXT NOT NULL,
    actor_admin_id BIGINT NOT NULL CHECK (actor_admin_id > 0),
    actor_subject_id TEXT NOT NULL CHECK (actor_subject_id <> ''),
    request_id UUID NOT NULL,
    action_key TEXT NOT NULL,
    action_version TEXT NOT NULL,
    input_fingerprint BYTEA NOT NULL CHECK (octet_length(input_fingerprint) = 32),
    record_id TEXT NOT NULL,
    record_revision TEXT NOT NULL,
    result JSONB NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (namespace, actor_admin_id, actor_subject_id, request_id)
);

-- +goose Down
DROP TABLE admin_delegated_receipts;
