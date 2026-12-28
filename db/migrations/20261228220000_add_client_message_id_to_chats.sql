-- +migrate Up
ALTER TABLE chats ADD COLUMN client_message_id text NULL;
CREATE UNIQUE INDEX uq_chats_sender_client_message ON chats (sender_id, client_message_id);

-- +migrate Down
DROP INDEX uq_chats_sender_client_message;
ALTER TABLE chats DROP COLUMN client_message_id;
