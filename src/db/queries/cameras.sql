-- name: ListCameras :many
SELECT * FROM cameras ORDER BY slug;

-- name: GetCameraBySlug :one
SELECT * FROM cameras WHERE slug = $1;

-- name: CreateCamera :one
INSERT INTO cameras (slug, name, host, port, framing, address, timeout_ms, retries, description, atem_input)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: UpdateCamera :one
UPDATE cameras
SET slug = $2, name = $3, host = $4, port = $5, framing = $6, address = $7,
    timeout_ms = $8, retries = $9, description = $10, atem_input = $11, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteCamera :execrows
DELETE FROM cameras WHERE slug = $1;
