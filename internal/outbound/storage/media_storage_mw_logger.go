package storage

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/retrykit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/telemetry"
	"github.com/sirupsen/logrus"
)

var _ MediaStorage = &MediaStorageMwLogger{}

type MediaStorageMwLogger struct {
	Next MediaStorage
}

func NewMediaStorageMwLogger(next MediaStorage) *MediaStorageMwLogger {
	return &MediaStorageMwLogger{
		Next: next,
	}
}

func (c *MediaStorageMwLogger) PresignRead(ctx context.Context, req dto.S3PresignReadRequest) (dto.S3PresignReadResponse, error) {
	ctx, span := telemetry.Start(ctx)
	defer span.End()

	res, err := retrykit.StorageRetryWithData(ctx, func() (dto.S3PresignReadResponse, error) {
		return c.Next.PresignRead(ctx, req)
	})
	telemetry.RecordError(span, err)

	// The reason only the count is logged is because each signed URL grants access to a private object.
	fields := logrus.Fields{
		"count": len(req.Keys),
	}
	logkit.LogMw(ctx, fields, err)

	return res, err
}
