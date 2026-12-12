package messaging

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockProducerImage2.go -pkg=mock . ImageProducer

type ImageProducer interface {
	SendImageUploaded(ctx context.Context, db *gorm.DB, event *dto.ImageUploadedEvent) error
	SendImageLiked(ctx context.Context, db *gorm.DB, event *dto.ImageLikedEvent) error
	SendImageCommented(ctx context.Context, db *gorm.DB, event *dto.ImageCommentedEvent) error
	SendImageDeleted(ctx context.Context, db *gorm.DB, event *dto.ImageDeletedEvent) error
	SendMentionSync(ctx context.Context, db *gorm.DB, event *dto.MentionSyncEvent) error
}
