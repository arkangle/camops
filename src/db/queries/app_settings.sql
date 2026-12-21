-- name: ListAppSettings :many
SELECT * FROM app_settings ORDER BY name;

-- name: SetAppSetting :exec
-- Saves one setting; updated_at only moves when the value changes.
INSERT INTO app_settings (name, value) VALUES ($1, $2)
ON CONFLICT (name) DO UPDATE SET value = EXCLUDED.value, updated_at = now()
WHERE app_settings.value <> EXCLUDED.value;

-- name: GetAppSetting :one
SELECT * FROM app_settings WHERE name = $1;
