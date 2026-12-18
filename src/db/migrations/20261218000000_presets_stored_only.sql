-- +goose Up
-- A preset is recorded only when stored through camops: drop rows that were
-- created by a recall alone, and require stored_at from now on.
DELETE FROM camera_presets WHERE stored_at IS NULL;
ALTER TABLE camera_presets ALTER COLUMN stored_at SET NOT NULL;

-- +goose Down
ALTER TABLE camera_presets ALTER COLUMN stored_at DROP NOT NULL;
