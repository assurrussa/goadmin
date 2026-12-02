-- +goose Up
ALTER TABLE goadmin_branding ADD COLUMN palette_id text NOT NULL DEFAULT ''
    CHECK (palette_id IN ('', 'ocean', 'graphite', 'emerald', 'violet', 'mono'));

-- +goose Down
ALTER TABLE goadmin_branding DROP COLUMN palette_id;
