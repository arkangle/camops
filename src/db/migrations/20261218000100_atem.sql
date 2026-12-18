-- +goose Up
-- Which ATEM switcher input each camera feeds (NULL: not on the switcher).
ALTER TABLE cameras
  ADD COLUMN atem_input INTEGER CHECK (atem_input BETWEEN 1 AND 40),
  ADD CONSTRAINT cameras_atem_input_key UNIQUE (atem_input);

-- The one ATEM switcher camops controls. A single row; an empty host means no
-- switcher is configured.
CREATE TABLE atem_settings (
  id         BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
  host       TEXT NOT NULL DEFAULT '',
  port       INTEGER NOT NULL DEFAULT 9910 CHECK (port BETWEEN 1 AND 65535),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE atem_settings;
ALTER TABLE cameras DROP COLUMN atem_input;
