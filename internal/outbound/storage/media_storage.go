package storage

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

//go:generate moq -out=../../mock/MockStorageMedia.go -pkg=mock . MediaStorage

// MediaStorage grants time-limited read access to private stored media.
type MediaStorage interface {
	PresignRead(ctx context.Context, req dto.S3PresignReadRequest) (dto.S3PresignReadResponse, error)
}

var _ MediaStorage = &MediaStorageImpl{}

type MediaStorageImpl struct {
	engine *s3Engine
}

func NewMediaStorage(cfg *config.Config, awsS3Client *s3.Client) *MediaStorageImpl {
	return &MediaStorageImpl{
		engine: &s3Engine{
			Cfg:         cfg,
			AWSS3Client: awsS3Client,
		},
	}
}
