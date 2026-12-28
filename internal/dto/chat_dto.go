package dto

import "time"

// SendChatRequest is the input for POST /api/chats. A client that repeats a
// request with the same client_message_id gets the message stored first.
type SendChatRequest struct {
	RecipientID     int64  `json:"recipient_id"      validate:"required,gt=0"`
	Content         string `json:"content"           validate:"required,max=2000"`
	ClientMessageID string `json:"client_message_id" validate:"omitempty,max=64"`
}

type ChatResponse struct {
	ID          int64      `json:"id"`
	SenderID    int64      `json:"sender_id"`
	RecipientID int64      `json:"recipient_id"`
	Content     string     `json:"content"`
	ReadAt      *time.Time `json:"read_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type ChatResponseList []ChatResponse

type GetThreadRequest struct {
	PeerID int64 `json:"peer_id" validate:"required,gt=0"`
	Page   PageRequest
}

type ThreadResponse = CursorPage[ChatResponseList]

type ConversationResponse struct {
	PeerID       int64        `json:"peer_id"`
	PeerName     string       `json:"peer_name"`
	PeerUsername string       `json:"peer_username"`
	LastChat     ChatResponse `json:"last_chat"`
	UnreadCount  int64        `json:"unread_count"`
}

type ConversationResponseList []ConversationResponse

// ListConversationsRequest is the input for GET /api/chats/conversations.
type ListConversationsRequest struct {
	Page PageRequest
}

type ConversationsResponse = CursorPage[ConversationResponseList]

type MarkChatReadRequest struct {
	PeerID int64 `json:"peer_id" validate:"required,gt=0"`
}

type UnreadChatCountResponse struct {
	UnreadCount int64 `json:"unread_count"`
}
