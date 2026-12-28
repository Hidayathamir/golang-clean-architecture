package mediausecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/telemetry"
	"github.com/sirupsen/logrus"
)

var _ MediaUsecase = &MediaUsecaseMwLogger{}

type MediaUsecaseMwLogger struct {
	Next MediaUsecase
}

func NewMediaUsecaseMwLogger(next MediaUsecase) *MediaUsecaseMwLogger {
	return &MediaUsecaseMwLogger{
		Next: next,
	}
}

func (u *MediaUsecaseMwLogger) SignReadURLs(ctx context.Context, urls []*string) error {
	ctx, span := telemetry.Start(ctx)
	defer span.End()

	err := u.Next.SignReadURLs(ctx, urls)
	telemetry.RecordError(span, err)

	fields := logrus.Fields{
		"count": len(urls),
	}
	logkit.LogMw(ctx, fields, err)

	return err
}
