package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryStoryView.go -pkg=mock . StoryViewRepository

type StoryViewRepository interface {
	CreateIfAbsent(ctx context.Context, db *gorm.DB, storyView *entity.StoryView) (bool, error)
	FindSeenStoryIDsByViewerID(ctx context.Context, db *gorm.DB, storyIDs []int64, viewerID int64) ([]int64, error)
	FindViewersByStoryID(ctx context.Context, db *gorm.DB, storyViewerList *entity.StoryViewerList, storyID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
}

var _ StoryViewRepository = &StoryViewRepositoryImpl{}

type StoryViewRepositoryImpl struct {
	Cfg *config.Config
}

func NewStoryViewRepository(cfg *config.Config) *StoryViewRepositoryImpl {
	return &StoryViewRepositoryImpl{
		Cfg: cfg,
	}
}
