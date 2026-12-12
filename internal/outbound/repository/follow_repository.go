package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryFollow.go -pkg=mock . FollowRepository

type FollowRepository interface {
	Create(ctx context.Context, db *gorm.DB, follow *entity.Follow) error
	FindByFollowingID(ctx context.Context, db *gorm.DB, followList *entity.FollowList, followingID int64) error
	FindFollowersByFollowingID(ctx context.Context, db *gorm.DB, followList *entity.FollowList, followingID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	FindFollowingsByFollowerID(ctx context.Context, db *gorm.DB, followList *entity.FollowList, followerID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	DeleteByFollowerIDAndFollowingID(ctx context.Context, db *gorm.DB, followerID int64, followingID int64) (int64, error)
}

var _ FollowRepository = &FollowRepositoryImpl{}

type FollowRepositoryImpl struct {
	Cfg *config.Config
}

func NewFollowRepository(cfg *config.Config) *FollowRepositoryImpl {
	return &FollowRepositoryImpl{
		Cfg: cfg,
	}
}
