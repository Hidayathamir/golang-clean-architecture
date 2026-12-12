-- +migrate Up
ALTER TABLE users ADD COLUMN notification_pull_seen_at TIMESTAMPTZ;
CREATE INDEX idx_images_created_at_id ON images (created_at DESC, id DESC) WHERE deleted_at IS NULL;

-- +migrate Down
DROP INDEX IF EXISTS idx_images_created_at_id;
ALTER TABLE users DROP COLUMN IF EXISTS notification_pull_seen_at;
