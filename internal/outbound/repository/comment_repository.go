package repository

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryComment.go -pkg=mock . CommentRepository

type CommentRepository interface {
	Create(ctx context.Context, db *gorm.DB, comment *entity.Comment) error
	FindByID(ctx context.Context, db *gorm.DB, comment *entity.Comment, id int64) error
	FindTopLevelByImageID(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, imageID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	FindReplyPreviews(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, parentIDs []int64, perParent int) error
	FindReplies(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, parentID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error
	CountRepliesByParentIDs(ctx context.Context, db *gorm.DB, parentIDs []int64) (map[int64]int64, error)
	FindRepliesByParentIDs(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, parentIDs []int64) error
	DeleteByID(ctx context.Context, db *gorm.DB, comment *entity.Comment) error
	DeleteRepliesByParentID(ctx context.Context, db *gorm.DB, parentCommentID int64) (int64, error)
	UpdateCommentByID(ctx context.Context, db *gorm.DB, id int64, text string) error
}

var _ CommentRepository = &CommentRepositoryImpl{}

type CommentRepositoryImpl struct {
	Cfg *config.Config
}

func NewCommentRepository(cfg *config.Config) *CommentRepositoryImpl {
	return &CommentRepositoryImpl{
		Cfg: cfg,
	}
}
