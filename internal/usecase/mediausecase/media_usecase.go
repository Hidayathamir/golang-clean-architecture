package mediausecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
)

//go:generate moq -out=../../mock/MockUsecaseMedia.go -pkg=mock . MediaUsecase

// MediaUsecase turns stored media URLs into URLs a viewer can fetch.
type MediaUsecase interface {
	SignReadURLs(ctx context.Context, urls []*string) error
	SignAvatarURLs(ctx context.Context, avatars dto.AvatarURLList) error
	StoredAvatarURL(ctx context.Context, userID int64, url string) (string, error)
}

var _ MediaUsecase = &MediaUsecaseImpl{}

type MediaUsecaseImpl struct {
	Cfg *config.Config

	MediaStorage storage.MediaStorage
}

func NewMediaUsecase(
	Config *config.Config,

	MediaStorage storage.MediaStorage,
) *MediaUsecaseImpl {
	return &MediaUsecaseImpl{
		Cfg: Config,

		MediaStorage: MediaStorage,
	}
}
