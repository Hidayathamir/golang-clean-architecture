package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryNotification.go -pkg=mock . NotificationRepository

//go:generate moq -out=../../mock/MockRepositoryNotification.go -pkg=mock . NotificationRepository
type NotificationRepository interface {
	Create(ctx context.Context, db *gorm.DB, notification *entity.Notification) error
	FindByID(ctx context.Context, db *gorm.DB, notification *entity.Notification, id int64) error
	FindByUserID(ctx context.Context, db *gorm.DB, notificationList *entity.NotificationList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	MarkReadByID(ctx context.Context, db *gorm.DB, userID int64, notificationID int64) (int64, error)
	MarkAllReadByUserID(ctx context.Context, db *gorm.DB, userID int64) (int64, error)
	CountUnreadByUserID(ctx context.Context, db *gorm.DB, userID int64) (int64, error)
	FindMentionedUserIDsBySource(ctx context.Context, db *gorm.DB, sourceType string, sourceID int64) ([]int64, error)
	CreateMentionIfAbsent(ctx context.Context, db *gorm.DB, notification *entity.Notification) (bool, error)
	DeleteMentionsExceptUsers(ctx context.Context, db *gorm.DB, sourceType string, sourceID int64, keepUserIDs []int64) error
	FindTaggedUserIDsByImageID(ctx context.Context, db *gorm.DB, imageID int64) ([]int64, error)
	CreateTagIfAbsent(ctx context.Context, db *gorm.DB, notification *entity.Notification) (bool, error)
	DeleteTagsExceptUsers(ctx context.Context, db *gorm.DB, imageID int64, keepUserIDs []int64) error
}

var _ NotificationRepository = &NotificationRepositoryImpl{}

type NotificationRepositoryImpl struct {
	Cfg *config.Config
}

func NewNotificationRepository(cfg *config.Config) *NotificationRepositoryImpl {
	return &NotificationRepositoryImpl{
		Cfg: cfg,
	}
}
