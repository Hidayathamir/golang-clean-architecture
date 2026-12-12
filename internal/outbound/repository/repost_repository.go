package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryRepost.go -pkg=mock . RepostRepository

type RepostRepository interface {
	Create(ctx context.Context, db *gorm.DB, repost *entity.Repost) error
	DeleteByUserIDAndImageID(ctx context.Context, db *gorm.DB, userID int64, imageID int64) (int64, error)
	// The reason FindImagesByUserID returns the user's own posts and the posts they is because
	// reposted, merged newest activity first.
	FindImagesByUserID(ctx context.Context, db *gorm.DB, imageList *entity.ImageActivityList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	// The reason FindImagesByFollowerID returns posts from the followed users, including is because
	// the posts those users reposted, merged newest activity first.
	FindImagesByFollowerID(ctx context.Context, db *gorm.DB, imageList *entity.ImageActivityList, followerID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	// The reason FindRepostedImagesByUserID returns only the user's reposts, newest first.
	FindRepostedImagesByUserID(ctx context.Context, db *gorm.DB, imageList *entity.ImageActivityList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
}

var _ RepostRepository = &RepostRepositoryImpl{}

type RepostRepositoryImpl struct {
	Cfg *config.Config
}

func NewRepostRepository(cfg *config.Config) *RepostRepositoryImpl {
	return &RepostRepositoryImpl{
		Cfg: cfg,
	}
}
