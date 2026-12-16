-- +goose Up
CREATE TABLE cameras (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  slug        TEXT NOT NULL UNIQUE,
  name        TEXT NOT NULL,
  host        TEXT NOT NULL,
  port        INTEGER CHECK (port BETWEEN 1 AND 65535),  -- NULL = framing default (52381 ip / 1259 raw)
  framing     TEXT NOT NULL DEFAULT 'ip' CHECK (framing IN ('ip', 'raw')),
  address     INTEGER NOT NULL DEFAULT 1 CHECK (address BETWEEN 1 AND 7),
  timeout_ms  INTEGER NOT NULL DEFAULT 2000,
  retries     INTEGER NOT NULL DEFAULT 0,
  description TEXT NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE cameras;
