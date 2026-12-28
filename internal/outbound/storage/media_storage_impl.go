package storage

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
)

func (c *MediaStorageImpl) PresignRead(ctx context.Context, req dto.S3PresignReadRequest) (dto.S3PresignReadResponse, error) {
	return c.engine.PresignRead(ctx, req)
}
