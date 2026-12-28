package hashtagusecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/mediausecase"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockUsecaseHashtag.go -pkg=mock . HashtagUsecase

type HashtagUsecase interface {
	SyncImageHashtags(ctx context.Context, db *gorm.DB, req dto.SyncImageHashtagsRequest) error
	RemoveImageHashtags(ctx context.Context, db *gorm.DB, req dto.RemoveImageHashtagsRequest) error
	GetImagesByTag(ctx context.Context, req dto.HashtagImagesRequest) (dto.HashtagImagesResponse, error)
}

var _ HashtagUsecase = &HashtagUsecaseImpl{}

type HashtagUsecaseImpl struct {
	Cfg *config.Config
	DB  *gorm.DB

	HashtagRepository repository.HashtagRepository

	MediaUsecase mediausecase.MediaUsecase
}

func NewHashtagUsecase(
	Config *config.Config,
	DB *gorm.DB,

	HashtagRepository repository.HashtagRepository,
	MediaUsecase mediausecase.MediaUsecase,
) *HashtagUsecaseImpl {
	return &HashtagUsecaseImpl{
		Cfg: Config,
		DB:  DB,

		HashtagRepository: HashtagRepository,

		MediaUsecase: MediaUsecase,
	}
}
