-- name: ListCameraPresets :many
SELECT * FROM camera_presets WHERE camera_id = $1 ORDER BY number;

-- name: MarkPresetStored :exec
INSERT INTO camera_presets (camera_id, number, stored_at)
VALUES ($1, $2, now())
ON CONFLICT (camera_id, number) DO UPDATE SET stored_at = now();

-- name: MarkPresetRecalled :exec
-- Only a store records a preset; a recall just updates one already recorded.
UPDATE camera_presets SET recalled_at = now() WHERE camera_id = $1 AND number = $2;

-- name: DeleteCameraPreset :exec
DELETE FROM camera_presets WHERE camera_id = $1 AND number = $2;
