package messaging

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockProducerUser2.go -pkg=mock . UserProducer

type UserProducer interface {
	SendUserFollowed(ctx context.Context, db *gorm.DB, event *dto.UserFollowedEvent) error
}
