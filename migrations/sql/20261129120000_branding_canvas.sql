-- +goose Up
ALTER TABLE goadmin_branding
    ADD COLUMN link_color jsonb NOT NULL DEFAULT '{"light":"","dark":""}',
    ADD COLUMN canvas_background jsonb NOT NULL DEFAULT '{"light":{"mode":"inherit","color":"","colorEnd":""},"dark":{"mode":"inherit","color":"","colorEnd":""}}';

-- +goose Down
ALTER TABLE goadmin_branding DROP COLUMN canvas_background, DROP COLUMN link_color;
