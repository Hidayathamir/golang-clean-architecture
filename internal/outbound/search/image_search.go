package search

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
)

//go:generate moq -out=../../mock/MockSearchImage.go -pkg=mock . ImageSearch

type ImageSearch interface {
	IndexImage(ctx context.Context, document *dto.ImageDocument) error
	SearchImages(ctx context.Context, imageList *entity.ImageList, cursorCreatedAt time.Time, cursorID int64, limit int) error
	SearchImagesByCaption(ctx context.Context, imageList *entity.ImageList, query string, cursorCreatedAt time.Time, cursorID int64, limit int) error
	DeleteImage(ctx context.Context, id int64) error
}
