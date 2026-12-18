-- name: ListCameraPresets :many
SELECT * FROM camera_presets WHERE camera_id = $1 ORDER BY number;

-- name: MarkPresetStored :exec
INSERT INTO camera_presets (camera_id, number, stored_at)
VALUES ($1, $2, now())
ON CONFLICT (camera_id, number) DO UPDATE SET stored_at = now();

-- name: MarkPresetRecalled :exec
INSERT INTO camera_presets (camera_id, number, recalled_at)
VALUES ($1, $2, now())
ON CONFLICT (camera_id, number) DO UPDATE SET recalled_at = now();

-- name: DeleteCameraPreset :exec
DELETE FROM camera_presets WHERE camera_id = $1 AND number = $2;
