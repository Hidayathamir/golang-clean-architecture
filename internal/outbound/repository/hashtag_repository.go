package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryHashtag.go -pkg=mock . HashtagRepository

type HashtagRepository interface {
	UpsertByNames(ctx context.Context, db *gorm.DB, hashtagList *entity.HashtagList) error
	FindByName(ctx context.Context, db *gorm.DB, hashtag *entity.Hashtag, name string) error
	ReplaceImageHashtags(ctx context.Context, db *gorm.DB, imageID int64, hashtagIDs []int64) error
	DeleteImageHashtagsByImageID(ctx context.Context, db *gorm.DB, imageID int64) error
	FindImagesByHashtagID(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, hashtagID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
}

var _ HashtagRepository = &HashtagRepositoryImpl{}

type HashtagRepositoryImpl struct {
	Cfg *config.Config
}

func NewHashtagRepository(cfg *config.Config) *HashtagRepositoryImpl {
	return &HashtagRepositoryImpl{
		Cfg: cfg,
	}
}
