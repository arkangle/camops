-- +goose Up
-- A shot's saved exposure and white balance, set again after the move on
-- recall. NULL leaves that part alone (shots stored before this, or a camera
-- that wouldn't report it). Each value is only kept for the modes that use it.
ALTER TABLE button_shots
  ADD COLUMN ae_mode TEXT CHECK (ae_mode IN ('auto', 'manual', 'shutter', 'iris', 'bright')),
  ADD COLUMN iris    SMALLINT CHECK (iris BETWEEN 0 AND 255),
  ADD COLUMN shutter SMALLINT CHECK (shutter BETWEEN 0 AND 255),
  ADD COLUMN gain    SMALLINT CHECK (gain BETWEEN 0 AND 255),
  ADD COLUMN bright  SMALLINT CHECK (bright BETWEEN 0 AND 255),
  ADD COLUMN expcomp SMALLINT CHECK (expcomp BETWEEN 0 AND 255),
  ADD COLUMN wb_mode TEXT CHECK (wb_mode IN ('auto', 'indoor', 'outdoor', 'one-push', 'atw', 'manual')),
  ADD COLUMN rgain   SMALLINT CHECK (rgain BETWEEN 0 AND 255),
  ADD COLUMN bgain   SMALLINT CHECK (bgain BETWEEN 0 AND 255);

-- +goose Down
ALTER TABLE button_shots
  DROP COLUMN ae_mode, DROP COLUMN iris, DROP COLUMN shutter, DROP COLUMN gain, DROP COLUMN bright,
  DROP COLUMN expcomp, DROP COLUMN wb_mode, DROP COLUMN rgain, DROP COLUMN bgain;
