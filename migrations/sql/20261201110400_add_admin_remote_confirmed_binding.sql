-- +goose Up
ALTER TABLE admin_confirmed_actions
    ADD COLUMN remote_grant_id UUID,
    ADD COLUMN remote_actor_subject_id UUID,
    ADD CONSTRAINT admin_confirmed_actions_remote_binding_check
        CHECK (
            (remote_grant_id IS NULL AND remote_actor_subject_id IS NULL)
            OR (remote_grant_id IS NOT NULL AND remote_actor_subject_id IS NOT NULL AND action_key ~ '^remote:[a-f0-9]{64}$'
                AND (state <> 'pending' OR binding_id = remote_grant_id::text))
        );

-- +goose Down
ALTER TABLE admin_confirmed_actions
    DROP CONSTRAINT admin_confirmed_actions_remote_binding_check,
    DROP COLUMN remote_grant_id,
    DROP COLUMN remote_actor_subject_id;
