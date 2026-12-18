-- +goose Up
-- A broadcast is a saved production setup: its cameras (in tile order) and its
-- named buttons. Each button has one shot per camera it moves.
CREATE TABLE broadcasts (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name        TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE broadcast_cameras (
  broadcast_id BIGINT NOT NULL REFERENCES broadcasts (id) ON DELETE CASCADE,
  camera_id    BIGINT NOT NULL REFERENCES cameras (id) ON DELETE CASCADE,
  position     INTEGER NOT NULL,
  PRIMARY KEY (broadcast_id, camera_id)
);

CREATE TABLE broadcast_buttons (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  broadcast_id BIGINT NOT NULL REFERENCES broadcasts (id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  position     INTEGER NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX broadcast_buttons_broadcast_idx ON broadcast_buttons (broadcast_id, position);

-- A shot either recalls a camera preset, or moves to stored pan/tilt/zoom
-- (and optionally focus).
CREATE TABLE button_shots (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  button_id  BIGINT NOT NULL REFERENCES broadcast_buttons (id) ON DELETE CASCADE,
  camera_id  BIGINT NOT NULL REFERENCES cameras (id) ON DELETE CASCADE,
  preset     INTEGER CHECK (preset BETWEEN 0 AND 254),
  pan        INTEGER,
  tilt       INTEGER,
  zoom       INTEGER,
  focus_mode TEXT CHECK (focus_mode IN ('auto', 'manual')),
  focus      INTEGER,
  UNIQUE (button_id, camera_id),
  CHECK (preset IS NOT NULL OR (pan IS NOT NULL AND tilt IS NOT NULL AND zoom IS NOT NULL))
);

-- +goose Down
DROP TABLE button_shots;
DROP TABLE broadcast_buttons;
DROP TABLE broadcast_cameras;
DROP TABLE broadcasts;
