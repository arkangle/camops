-- +goose Up
-- Presets camops knows are set on each camera. VISCA cannot be asked which
-- presets exist, so the API records stores, recalls and clears here.
CREATE TABLE camera_presets (
  camera_id   BIGINT NOT NULL REFERENCES cameras (id) ON DELETE CASCADE,
  number      INTEGER NOT NULL CHECK (number BETWEEN 0 AND 254),
  -- NULL when the preset was only ever recalled through camops, i.e. it was
  -- stored some other way (the camera's remote or web page).
  stored_at   TIMESTAMPTZ,
  recalled_at TIMESTAMPTZ,
  PRIMARY KEY (camera_id, number)
);

-- +goose Down
DROP TABLE camera_presets;
