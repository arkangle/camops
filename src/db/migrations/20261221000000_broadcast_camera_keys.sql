-- +goose Up
-- The key that selects each camera on the broadcast page: one lower-case
-- character or a function key F1-F12; NULL for none. Existing broadcasts keep
-- the 1-9 keys they had by order.
ALTER TABLE broadcast_cameras ADD COLUMN key TEXT
  CONSTRAINT broadcast_cameras_key_check
  CHECK ((char_length(key) = 1 AND key = lower(key)) OR key ~ '^F([1-9]|1[0-2])$');
ALTER TABLE broadcast_cameras ADD CONSTRAINT broadcast_cameras_key_unique UNIQUE (broadcast_id, key);
UPDATE broadcast_cameras SET key = (position + 1)::text WHERE position < 9;

-- +goose Down
ALTER TABLE broadcast_cameras DROP COLUMN key;
