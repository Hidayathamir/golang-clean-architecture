package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryImageTag.go -pkg=mock . ImageTagRepository

type ImageTagRepository interface {
	ReplaceImageTags(ctx context.Context, db *gorm.DB, imageID int64, tagList entity.ImageTagList) error
	DeleteByImageID(ctx context.Context, db *gorm.DB, imageID int64) error
	FindByImageID(ctx context.Context, db *gorm.DB, tagList *entity.ImageTagList, imageID int64) error
	FindImagesByTaggedUserID(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, taggedUserID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
}

var _ ImageTagRepository = &ImageTagRepositoryImpl{}

type ImageTagRepositoryImpl struct {
	Cfg *config.Config
}

func NewImageTagRepository(cfg *config.Config) *ImageTagRepositoryImpl {
	return &ImageTagRepositoryImpl{
		Cfg: cfg,
	}
}
