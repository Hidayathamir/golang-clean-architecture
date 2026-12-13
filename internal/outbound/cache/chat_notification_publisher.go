package cache

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/redis/go-redis/v9"
)

//go:generate moq -out=../../mock/MockCacheChatNotificationPublisher.go -pkg=mock . ChatNotificationPublisher

type ChatNotificationPublisher interface {
	Publish(ctx context.Context, userID int64, notification dto.NotificationResponse) error
}

var _ ChatNotificationPublisher = &ChatNotificationPublisherImpl{}

type ChatNotificationPublisherImpl struct {
	engine *notificationEngine
}

func NewChatNotificationPublisher(client *redis.Client) *ChatNotificationPublisherImpl {
	return &ChatNotificationPublisherImpl{
		engine: &notificationEngine{
			client: client,
		},
	}
}
