package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryChat.go -pkg=mock . ChatRepository

//go:generate moq -out=../../mock/MockRepositoryChat.go -pkg=mock . ChatRepository
type ChatRepository interface {
	Create(ctx context.Context, db *gorm.DB, chat *entity.Chat) error
	FindByClientMessageID(ctx context.Context, db *gorm.DB, chat *entity.Chat, senderID int64, clientMessageID string) error
	FindThread(ctx context.Context, db *gorm.DB, chatList *entity.ChatList, userID, peerID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	ListConversations(ctx context.Context, db *gorm.DB, conversations *entity.ConversationList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	MarkThreadRead(ctx context.Context, db *gorm.DB, userID, peerID int64, readAt time.Time) (int64, error)
	CountUnread(ctx context.Context, db *gorm.DB, userID int64) (int64, error)
}

var _ ChatRepository = &ChatRepositoryImpl{}

type ChatRepositoryImpl struct {
	Cfg *config.Config
}

func NewChatRepository(cfg *config.Config) *ChatRepositoryImpl {
	return &ChatRepositoryImpl{
		Cfg: cfg,
	}
}
