package messaging

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockProducerImage2.go -pkg=mock . ImageProducer

type ImageProducer interface {
	SendImageUploaded(ctx context.Context, db *gorm.DB, event *dto.ImageUploadedEvent) error
	SendImageLiked(ctx context.Context, db *gorm.DB, event *dto.ImageLikedEvent) error
	SendImageCommented(ctx context.Context, db *gorm.DB, event *dto.ImageCommentedEvent) error
	SendImageUpdated(ctx context.Context, db *gorm.DB, event *dto.ImageUpdatedEvent) error
	SendImageDeleted(ctx context.Context, db *gorm.DB, event *dto.ImageDeletedEvent) error
	SendMentionSync(ctx context.Context, db *gorm.DB, event *dto.MentionSyncEvent) error
}

var _ ImageProducer = &ImageProducerImpl{}

type ImageProducerImpl struct {
	Cfg              *config.Config
	OutboxRepository repository.OutboxRepository
}

func NewImageProducer(cfg *config.Config, outboxRepository repository.OutboxRepository) *ImageProducerImpl {
	return &ImageProducerImpl{
		Cfg:              cfg,
		OutboxRepository: outboxRepository,
	}
}
