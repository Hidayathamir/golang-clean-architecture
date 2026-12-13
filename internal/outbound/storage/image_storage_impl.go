package storage

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
)

func (c *ImageStorageImpl) UploadImage(ctx context.Context, req dto.S3UploadImageRequest) (url string, err error) {
	return c.engine.UploadImage(ctx, req)
}

func (c *ImageStorageImpl) PresignUploadImage(ctx context.Context, req dto.S3PresignUploadRequest) (dto.S3PresignUploadResponse, error) {
	return c.engine.PresignUploadImage(ctx, req)
}

func (c *ImageStorageImpl) ObjectExists(ctx context.Context, req dto.S3ObjectExistsRequest) (dto.S3ObjectExistsResponse, error) {
	return c.engine.ObjectExists(ctx, req)
}

func (c *ImageStorageImpl) DeleteObject(ctx context.Context, req dto.S3DeleteObjectRequest) (dto.S3DeleteObjectResponse, error) {
	return c.engine.DeleteObject(ctx, req)
}
