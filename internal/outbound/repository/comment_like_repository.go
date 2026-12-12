package repository

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockRepositoryCommentLike.go -pkg=mock . CommentLikeRepository

type CommentLikeRepository interface {
	Create(ctx context.Context, db *gorm.DB, commentLike *entity.CommentLike) error
	DeleteByUserIDAndCommentID(ctx context.Context, db *gorm.DB, userID int64, commentID int64) (int64, error)
	CountByCommentIDs(ctx context.Context, db *gorm.DB, commentIDs []int64) (map[int64]int64, error)
	FindLikedCommentIDs(ctx context.Context, db *gorm.DB, userID int64, commentIDs []int64) (map[int64]struct{}, error)
}

var _ CommentLikeRepository = &CommentLikeRepositoryImpl{}

type CommentLikeRepositoryImpl struct {
	Cfg *config.Config
}

func NewCommentLikeRepository(cfg *config.Config) *CommentLikeRepositoryImpl {
	return &CommentLikeRepositoryImpl{
		Cfg: cfg,
	}
}
