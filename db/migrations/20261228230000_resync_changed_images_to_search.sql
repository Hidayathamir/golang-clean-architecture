-- +migrate Up
INSERT INTO outboxes (topic, key, payload, status)
SELECT 'image.updated', id::text, convert_to(json_build_object('id', id)::text, 'UTF8'), 'pending'
FROM images
WHERE updated_at > created_at OR deleted_at IS NOT NULL
ORDER BY id;

-- +migrate Down
DELETE FROM outboxes WHERE topic = 'image.updated' AND status = 'pending' AND trace_context IS NULL;
