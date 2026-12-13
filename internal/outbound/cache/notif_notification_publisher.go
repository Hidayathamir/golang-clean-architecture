package cache

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/redis/go-redis/v9"
)

//go:generate moq -out=../../mock/MockCacheNotifNotificationPublisher.go -pkg=mock . NotifNotificationPublisher

type NotifNotificationPublisher interface {
	Publish(ctx context.Context, userID int64, notification dto.NotificationResponse) error
}

var _ NotifNotificationPublisher = &NotifNotificationPublisherImpl{}

type NotifNotificationPublisherImpl struct {
	engine *notificationEngine
}

func NewNotifNotificationPublisher(client *redis.Client) *NotifNotificationPublisherImpl {
	return &NotifNotificationPublisherImpl{
		engine: &notificationEngine{
			client: client,
		},
	}
}
