package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryStory.go -pkg=mock . StoryRepository

type StoryRepository interface {
	Create(ctx context.Context, db *gorm.DB, story *entity.Story) error
	FindByID(ctx context.Context, db *gorm.DB, story *entity.Story, id int64) error
	FindActiveByUserID(ctx context.Context, db *gorm.DB, storyList *entity.StoryList, userID int64, now time.Time, cursorCreatedAt time.Time, cursorID int64, limit int) error
	FindFeedAuthorsLatest(ctx context.Context, db *gorm.DB, storyList *entity.StoryList, followerID int64, now time.Time, cursorCreatedAt time.Time, cursorID int64, limit int) error
	FindActivePreviews(ctx context.Context, db *gorm.DB, storyList *entity.StoryList, userIDs []int64, now time.Time, perUser int) error
	DeleteByID(ctx context.Context, db *gorm.DB, story *entity.Story) error
}

var _ StoryRepository = &StoryRepositoryImpl{}

type StoryRepositoryImpl struct {
	Cfg *config.Config
}

func NewStoryRepository(cfg *config.Config) *StoryRepositoryImpl {
	return &StoryRepositoryImpl{
		Cfg: cfg,
	}
}
