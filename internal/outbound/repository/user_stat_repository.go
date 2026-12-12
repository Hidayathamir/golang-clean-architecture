package repository

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryUserStat.go -pkg=mock . UserStatRepository

type UserStatRepository interface {
	FindByUserID(ctx context.Context, db *gorm.DB, userStat *entity.UserStat, userID int64) error
	IncrementFollowerCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error
	IncrementFollowingCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error
	IncrementFollowerCountAndFollowingCountByID(ctx context.Context, db *gorm.DB, id int64, followerCount int, followingCount int) error
}

var _ UserStatRepository = &UserStatRepositoryImpl{}

type UserStatRepositoryImpl struct {
	Cfg *config.Config
}

func NewUserStatRepository(cfg *config.Config) *UserStatRepositoryImpl {
	return &UserStatRepositoryImpl{
		Cfg: cfg,
	}
}
