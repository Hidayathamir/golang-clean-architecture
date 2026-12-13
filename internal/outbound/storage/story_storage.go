package storage

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

//go:generate moq -out=../../mock/MockStorageStory.go -pkg=mock . StoryStorage

type StoryStorage interface {
	ObjectExists(ctx context.Context, req dto.S3ObjectExistsRequest) (dto.S3ObjectExistsResponse, error)
	DeleteObject(ctx context.Context, req dto.S3DeleteObjectRequest) (dto.S3DeleteObjectResponse, error)
}

var _ StoryStorage = &StoryStorageImpl{}

type StoryStorageImpl struct {
	engine *s3Engine
}

func NewStoryStorage(cfg *config.Config, awsS3Client *s3.Client) *StoryStorageImpl {
	return &StoryStorageImpl{
		engine: &s3Engine{
			Cfg:         cfg,
			AWSS3Client: awsS3Client,
		},
	}
}
