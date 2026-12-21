-- name: ListAtemSwitchers :many
SELECT * FROM atem_switchers ORDER BY name, id;

-- name: GetAtemSwitcher :one
SELECT * FROM atem_switchers WHERE id = $1;

-- name: CreateAtemSwitcher :one
INSERT INTO atem_switchers (name, host, port) VALUES ($1, $2, $3) RETURNING *;

-- name: UpdateAtemSwitcher :one
UPDATE atem_switchers SET name = $2, host = $3, port = $4, updated_at = now() WHERE id = $1 RETURNING *;

-- name: DeleteAtemSwitcher :execrows
DELETE FROM atem_switchers WHERE id = $1;

-- name: ListAtemSwitcherInputs :many
-- Each input of the switcher that a camera is on, with the camera's slug.
SELECT i.input, c.slug AS camera_slug
FROM atem_switcher_inputs i JOIN cameras c ON c.id = i.camera_id
WHERE i.switcher_id = $1 ORDER BY i.input;

-- name: ClearAtemSwitcherInput :exec
-- Frees an input, and the camera's other input on the same switcher if it
-- had one (a camera feeds at most one input of a switcher).
DELETE FROM atem_switcher_inputs
WHERE switcher_id = $1 AND (input = $2 OR camera_id = sqlc.narg(camera_id));

-- name: SetAtemSwitcherInput :exec
INSERT INTO atem_switcher_inputs (switcher_id, input, camera_id) VALUES ($1, $2, $3);

-- name: SetAtemSwitcherMixFrames :one
UPDATE atem_switchers SET mix_frames = $2, updated_at = now() WHERE id = $1 RETURNING *;
