package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositorySaved.go -pkg=mock . SavedRepository

type SavedRepository interface {
	Create(ctx context.Context, db *gorm.DB, savedPost *entity.SavedPost) error
	DeleteByUserIDAndImageID(ctx context.Context, db *gorm.DB, userID int64, imageID int64) (int64, error)
	FindImagesByUserID(ctx context.Context, db *gorm.DB, savedImageList *entity.SavedImageList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
}

var _ SavedRepository = &SavedRepositoryImpl{}

type SavedRepositoryImpl struct {
	Cfg *config.Config
}

func NewSavedRepository(cfg *config.Config) *SavedRepositoryImpl {
	return &SavedRepositoryImpl{
		Cfg: cfg,
	}
}
