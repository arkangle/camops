-- +goose Up
-- camops-wide preferences, shared by every browser: one row per setting.
-- Each name has its own allowed values; unknown names are refused.
CREATE TABLE app_settings (
  name       TEXT PRIMARY KEY,
  value      INTEGER NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT app_settings_value_check CHECK (
    CASE name
      WHEN 'pan_speed' THEN value BETWEEN 1 AND 24
      WHEN 'tilt_speed' THEN value BETWEEN 1 AND 20
      WHEN 'zoom_speed' THEN value BETWEEN 0 AND 7
      WHEN 'focus_speed' THEN value BETWEEN 0 AND 7
      -- How many preset buttons the preset grids show.
      WHEN 'preset_count' THEN value IN (9, 12, 16)
      ELSE false
    END
  )
);
INSERT INTO app_settings (name, value) VALUES
  ('pan_speed', 12), ('tilt_speed', 10), ('zoom_speed', 3), ('focus_speed', 3), ('preset_count', 16);

-- +goose Down
DROP TABLE app_settings;
