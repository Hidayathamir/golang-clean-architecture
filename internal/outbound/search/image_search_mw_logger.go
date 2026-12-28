package search

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/pagination"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/retrykit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/telemetry"
	"github.com/sirupsen/logrus"
)

var _ ImageSearch = &ImageSearchMwLogger{}

type ImageSearchMwLogger struct {
	Next ImageSearch
}

func NewImageSearchMwLogger(next ImageSearch) *ImageSearchMwLogger {
	return &ImageSearchMwLogger{
		Next: next,
	}
}

func (i *ImageSearchMwLogger) IndexImage(ctx context.Context, document *dto.ImageDocument, version int64) error {
	ctx, span := telemetry.Start(ctx)
	defer span.End()

	err := retrykit.SearchRetry(ctx, func() error {
		return i.Next.IndexImage(ctx, document, version)
	})
	telemetry.RecordError(span, err)

	fields := logrus.Fields{
		"document": document,
	}
	logkit.LogMw(ctx, fields, err)

	return err
}

func (i *ImageSearchMwLogger) SearchImages(ctx context.Context, imageList *entity.ImageList, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	ctx, span := telemetry.Start(ctx)
	defer span.End()

	err := retrykit.SearchRetry(ctx, func() error {
		return i.Next.SearchImages(ctx, imageList, cursorCreatedAt, cursorID, limit)
	})
	telemetry.RecordError(span, err)

	fields := logrus.Fields{
		"imageList": imageList,
		"limit":     limit,
	}
	logkit.LogMw(ctx, fields, err)

	return err
}

func (i *ImageSearchMwLogger) SearchImagesByCaption(ctx context.Context, hitList *entity.ImageHitList, query string, after pagination.Cursor, limit int) error {
	ctx, span := telemetry.Start(ctx)
	defer span.End()

	err := retrykit.SearchRetry(ctx, func() error {
		return i.Next.SearchImagesByCaption(ctx, hitList, query, after, limit)
	})
	telemetry.RecordError(span, err)

	fields := logrus.Fields{
		"hitList": hitList,
		"query":   query,
		"limit":   limit,
	}
	logkit.LogMw(ctx, fields, err)

	return err
}

func (i *ImageSearchMwLogger) DeleteImage(ctx context.Context, id int64, version int64) error {
	ctx, span := telemetry.Start(ctx)
	defer span.End()

	err := retrykit.SearchRetry(ctx, func() error {
		return i.Next.DeleteImage(ctx, id, version)
	})
	telemetry.RecordError(span, err)

	fields := logrus.Fields{
		"id": id,
	}
	logkit.LogMw(ctx, fields, err)

	return err
}
