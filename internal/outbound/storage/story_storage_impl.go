package storage

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
)

func (c *StoryStorageImpl) ObjectExists(ctx context.Context, req dto.S3ObjectExistsRequest) (dto.S3ObjectExistsResponse, error) {
	return c.engine.ObjectExists(ctx, req)
}

func (c *StoryStorageImpl) DeleteObject(ctx context.Context, req dto.S3DeleteObjectRequest) (dto.S3DeleteObjectResponse, error) {
	return c.engine.DeleteObject(ctx, req)
}
