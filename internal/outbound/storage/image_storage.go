package storage

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

//go:generate moq -out=../../mock/MockStorageImage.go -pkg=mock . ImageStorage

type ImageStorage interface {
	UploadImage(ctx context.Context, req dto.S3UploadImageRequest) (url string, err error)
	PresignUploadImage(ctx context.Context, req dto.S3PresignUploadRequest) (dto.S3PresignUploadResponse, error)
	ObjectExists(ctx context.Context, req dto.S3ObjectExistsRequest) (dto.S3ObjectExistsResponse, error)
	DeleteObject(ctx context.Context, req dto.S3DeleteObjectRequest) (dto.S3DeleteObjectResponse, error)
}

var _ ImageStorage = &ImageStorageImpl{}

type ImageStorageImpl struct {
	engine *s3Engine
}

func NewImageStorage(cfg *config.Config, awsS3Client *s3.Client) *ImageStorageImpl {
	return &ImageStorageImpl{
		engine: &s3Engine{
			Cfg:         cfg,
			AWSS3Client: awsS3Client,
		},
	}
}
