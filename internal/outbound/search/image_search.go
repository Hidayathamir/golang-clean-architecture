package search

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/pagination"
	"github.com/elastic/go-elasticsearch/v8"
)

//go:generate moq -out=../../mock/MockSearchImage.go -pkg=mock . ImageSearch

type ImageSearch interface {
	IndexImage(ctx context.Context, document *dto.ImageDocument, version int64) error
	SearchImages(ctx context.Context, imageList *entity.ImageList, cursorCreatedAt time.Time, cursorID int64, limit int) error
	SearchImagesByCaption(ctx context.Context, hitList *entity.ImageHitList, query string, after pagination.Cursor, limit int) error
	DeleteImage(ctx context.Context, id int64, version int64) error
}

var _ ImageSearch = &ImageSearchImpl{}

type ImageSearchImpl struct {
	client *elasticsearch.Client
}

func NewImageSearch(client *elasticsearch.Client) ImageSearch {
	return &ImageSearchImpl{
		client: client,
	}
}
