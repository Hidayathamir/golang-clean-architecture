package cache

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
)

func (p *NotifNotificationPublisherImpl) Publish(ctx context.Context, userID int64, notification dto.NotificationResponse) error {
	return p.engine.Publish(ctx, userID, notification)
}
