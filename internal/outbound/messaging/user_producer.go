package messaging

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockProducerUser2.go -pkg=mock . UserProducer

type UserProducer interface {
	SendUserFollowed(ctx context.Context, db *gorm.DB, event *dto.UserFollowedEvent) error
}

var _ UserProducer = &UserProducerImpl{}

type UserProducerImpl struct {
	Cfg              *config.Config
	OutboxRepository repository.OutboxRepository
}

func NewUserProducer(cfg *config.Config, outboxRepository repository.OutboxRepository) *UserProducerImpl {
	return &UserProducerImpl{
		Cfg:              cfg,
		OutboxRepository: outboxRepository,
	}
}
