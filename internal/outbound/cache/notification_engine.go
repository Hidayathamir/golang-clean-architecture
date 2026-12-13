package cache

import (
	"context"
	"encoding/json"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/cachekey"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/redis/go-redis/v9"
)

type notificationEngine struct {
	client *redis.Client
}

func (p *notificationEngine) Publish(ctx context.Context, userID int64, notification dto.NotificationResponse) error {
	payload, err := json.Marshal(notification)
	if err != nil {
		return errkit.AddFuncName(err, "cache.(*notificationEngine).Publish")
	}
	err = p.client.Publish(ctx, cachekey.NotificationChannel(userID), payload).Err()
	if err != nil {
		return errkit.AddFuncName(err, "cache.(*notificationEngine).Publish")
	}
	return nil
}
