package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryImage.go -pkg=mock . ImageRepository

type ImageRepository interface {
	RetireUnusedObject(ctx context.Context, db *gorm.DB, key string) (bool, error)
	Create(ctx context.Context, db *gorm.DB, image *entity.Image) error
	FindByID(ctx context.Context, db *gorm.DB, image *entity.Image, id int64) error
	FindByIDs(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, ids []int64) error
	FindByIDWithDeleted(ctx context.Context, db *gorm.DB, image *entity.Image, id int64) error
	FindFeedByFollowerID(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, followerID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	FindByUserID(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	DeleteByID(ctx context.Context, db *gorm.DB, image *entity.Image) error
	UpdateCaptionByID(ctx context.Context, db *gorm.DB, id int64, caption string) error
	IncrementCommentCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error
	IncrementLikeCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error
	FindCelebrityPostForFollower(ctx context.Context, db *gorm.DB, image *entity.Image, followerID int64, threshold int64, since time.Time, imageID int64) error
	FindCelebrityPostsForFollower(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, followerID int64, threshold int64, since time.Time, cursorCreatedAt time.Time, cursorID int64, limit int) error
	CountUnseenCelebrityPostsForFollower(ctx context.Context, db *gorm.DB, followerID int64, threshold int64, since time.Time) (int64, error)
}

var _ ImageRepository = &ImageRepositoryImpl{}

type ImageRepositoryImpl struct {
	Cfg *config.Config
}

func NewImageRepository(cfg *config.Config) *ImageRepositoryImpl {
	return &ImageRepositoryImpl{
		Cfg: cfg,
	}
}
