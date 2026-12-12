package cache

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/redis/go-redis/v9"
)

//go:generate moq -out=../../mock/MockCacheNotificationPublisher.go -pkg=mock . NotificationPublisher

//go:generate moq -out=../../mock/MockCacheNotificationPublisher.go -pkg=mock . NotificationPublisher
type NotificationPublisher interface {
	Publish(ctx context.Context, userID int64, notification dto.NotificationResponse) error
}

var _ NotificationPublisher = &NotificationPublisherImpl{}

type NotificationPublisherImpl struct {
	client *redis.Client
}

func NewNotificationPublisher(client *redis.Client) NotificationPublisher {
	return &NotificationPublisherImpl{
		client: client,
	}
}
