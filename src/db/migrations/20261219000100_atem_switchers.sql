-- +goose Up
-- Any number of saved ATEM switchers; each broadcast uses at most one.
CREATE TABLE atem_switchers (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  host       TEXT NOT NULL,
  port       INTEGER NOT NULL DEFAULT 9910 CHECK (port BETWEEN 1 AND 65535),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Which camera feeds each input of a switcher. A camera feeds at most one
-- input of a switcher, but can be on different inputs of different switchers.
CREATE TABLE atem_switcher_inputs (
  switcher_id BIGINT NOT NULL REFERENCES atem_switchers (id) ON DELETE CASCADE,
  input       INTEGER NOT NULL CHECK (input BETWEEN 1 AND 40),
  camera_id   BIGINT NOT NULL REFERENCES cameras (id) ON DELETE CASCADE,
  PRIMARY KEY (switcher_id, input),
  CONSTRAINT atem_switcher_inputs_camera_key UNIQUE (switcher_id, camera_id)
);

ALTER TABLE broadcasts
  ADD COLUMN atem_switcher_id BIGINT REFERENCES atem_switchers (id) ON DELETE SET NULL;

-- Carry the one configured switcher over, with its camera inputs, and keep
-- every existing broadcast on it.
INSERT INTO atem_switchers (name, host, port)
SELECT 'Switcher', host, port FROM atem_settings WHERE host <> '';
INSERT INTO atem_switcher_inputs (switcher_id, input, camera_id)
SELECT s.id, c.atem_input, c.id FROM cameras c CROSS JOIN atem_switchers s WHERE c.atem_input IS NOT NULL;
UPDATE broadcasts SET atem_switcher_id = (SELECT min(id) FROM atem_switchers);

ALTER TABLE cameras DROP COLUMN atem_input;
DROP TABLE atem_settings;

-- +goose Down
CREATE TABLE atem_settings (
  id         BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
  host       TEXT NOT NULL DEFAULT '',
  port       INTEGER NOT NULL DEFAULT 9910 CHECK (port BETWEEN 1 AND 65535),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE cameras
  ADD COLUMN atem_input INTEGER CHECK (atem_input BETWEEN 1 AND 40),
  ADD CONSTRAINT cameras_atem_input_key UNIQUE (atem_input);

-- Keep the first switcher and its inputs.
INSERT INTO atem_settings (host, port)
SELECT host, port FROM atem_switchers ORDER BY id LIMIT 1;
UPDATE cameras c SET atem_input = i.input
FROM atem_switcher_inputs i
WHERE i.camera_id = c.id AND i.switcher_id = (SELECT min(id) FROM atem_switchers);

ALTER TABLE broadcasts DROP COLUMN atem_switcher_id;
DROP TABLE atem_switcher_inputs;
DROP TABLE atem_switchers;
