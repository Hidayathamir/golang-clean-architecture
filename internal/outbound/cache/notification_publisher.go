package cache

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
)

//go:generate moq -out=../../mock/MockCacheNotificationPublisher.go -pkg=mock . NotificationPublisher

//go:generate moq -out=../../mock/MockCacheNotificationPublisher.go -pkg=mock . NotificationPublisher
type NotificationPublisher interface {
	Publish(ctx context.Context, userID int64, notification dto.NotificationResponse) error
}
