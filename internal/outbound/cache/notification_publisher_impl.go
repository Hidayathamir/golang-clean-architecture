package cache

import (
	"context"
	"encoding/json"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/cachekey"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
)

func (p *NotificationPublisherImpl) Publish(ctx context.Context, userID int64, notification dto.NotificationResponse) error {
	payload, err := json.Marshal(notification)
	if err != nil {
		return errkit.AddFuncName(err, "cache.(*NotificationPublisherImpl).Publish")
	}
	err = p.client.Publish(ctx, cachekey.NotificationChannel(userID), payload).Err()
	if err != nil {
		return errkit.AddFuncName(err, "cache.(*NotificationPublisherImpl).Publish")
	}
	return nil
}
