-- name: ListBroadcasts :many
SELECT b.*, (SELECT count(*) FROM broadcast_cameras bc WHERE bc.broadcast_id = b.id)::int AS camera_count
FROM broadcasts b ORDER BY b.name, b.id;

-- name: GetBroadcast :one
SELECT * FROM broadcasts WHERE id = $1;

-- name: CreateBroadcast :one
INSERT INTO broadcasts (name, description, atem_switcher_id) VALUES ($1, $2, $3) RETURNING *;

-- name: UpdateBroadcast :one
UPDATE broadcasts SET name = $2, description = $3, atem_switcher_id = $4, updated_at = now() WHERE id = $1 RETURNING *;

-- name: DeleteBroadcast :execrows
DELETE FROM broadcasts WHERE id = $1;

-- name: ListBroadcastCameras :many
-- The broadcast's cameras in tile order, each with its select key (or NULL).
SELECT sqlc.embed(c), bc.key FROM broadcast_cameras bc JOIN cameras c ON c.id = bc.camera_id
WHERE bc.broadcast_id = $1 ORDER BY bc.position;

-- name: ClearBroadcastCameras :exec
DELETE FROM broadcast_cameras WHERE broadcast_id = $1;

-- name: AddBroadcastCamera :exec
INSERT INTO broadcast_cameras (broadcast_id, camera_id, position, key) VALUES ($1, $2, $3, sqlc.narg(key));

-- name: DeleteShotsNotInBroadcast :exec
-- Drops shots on cameras that are no longer part of the button's broadcast.
DELETE FROM button_shots s USING broadcast_buttons b
WHERE s.button_id = b.id AND b.broadcast_id = $1
  AND NOT EXISTS (SELECT 1 FROM broadcast_cameras bc WHERE bc.broadcast_id = $1 AND bc.camera_id = s.camera_id);

-- name: ListBroadcastButtons :many
SELECT * FROM broadcast_buttons WHERE broadcast_id = $1 ORDER BY position, id;

-- name: GetBroadcastButton :one
SELECT * FROM broadcast_buttons WHERE id = $1 AND broadcast_id = $2;

-- name: CreateBroadcastButton :one
INSERT INTO broadcast_buttons (broadcast_id, name, position)
VALUES ($1, $2, (SELECT coalesce(max(position) + 1, 0) FROM broadcast_buttons WHERE broadcast_id = $1))
RETURNING *;

-- name: UpdateBroadcastButton :one
UPDATE broadcast_buttons SET name = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetBroadcastButtonPosition :exec
UPDATE broadcast_buttons SET position = $3 WHERE id = $1 AND broadcast_id = $2;

-- name: DeleteBroadcastButton :execrows
DELETE FROM broadcast_buttons WHERE id = $1 AND broadcast_id = $2;

-- name: ListBroadcastShots :many
-- Every shot of a broadcast's buttons, with the camera's slug.
SELECT s.*, c.slug AS camera_slug
FROM button_shots s
JOIN broadcast_buttons b ON b.id = s.button_id
JOIN cameras c ON c.id = s.camera_id
WHERE b.broadcast_id = $1
ORDER BY s.button_id, s.id;

-- name: ClearButtonShots :exec
DELETE FROM button_shots WHERE button_id = $1;

-- name: AddButtonShot :exec
INSERT INTO button_shots (button_id, camera_id, preset, pan, tilt, zoom, focus_mode, focus,
  ae_mode, iris, shutter, gain, bright, expcomp, wb_mode, rgain, bgain)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17);

-- name: SetShotPosition :exec
UPDATE button_shots SET pan = $3, tilt = $4, zoom = $5, focus_mode = $6, focus = $7
WHERE button_id = $1 AND camera_id = $2;

-- name: SetShotImage :exec
-- Replaces a shot's saved exposure and white balance (NULLs leave them alone on recall).
UPDATE button_shots SET ae_mode = $3, iris = $4, shutter = $5, gain = $6, bright = $7, expcomp = $8,
  wb_mode = $9, rgain = $10, bgain = $11
WHERE button_id = $1 AND camera_id = $2;
