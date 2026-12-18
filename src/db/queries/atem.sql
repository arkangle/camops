-- name: GetAtemSettings :one
-- The settings row, or the defaults when none has been saved.
SELECT host, port FROM atem_settings WHERE id
UNION ALL
SELECT '', 9910 WHERE NOT EXISTS (SELECT 1 FROM atem_settings)
LIMIT 1;

-- name: SetAtemSettings :one
INSERT INTO atem_settings (id, host, port) VALUES (true, $1, $2)
ON CONFLICT (id) DO UPDATE SET host = EXCLUDED.host, port = EXCLUDED.port, updated_at = now()
RETURNING host, port;
