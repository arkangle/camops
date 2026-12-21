-- +goose Up
-- Each switcher's Auto (mix transition) length in frames. camops sets it on
-- the switcher when it's saved, and again before each Auto if it differs.
ALTER TABLE atem_switchers
  ADD COLUMN mix_frames INTEGER NOT NULL DEFAULT 25 CHECK (mix_frames BETWEEN 1 AND 250);

-- +goose Down
ALTER TABLE atem_switchers DROP COLUMN mix_frames;
