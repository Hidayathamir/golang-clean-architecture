package savedusecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/mediausecase"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockUsecaseSaved.go -pkg=mock . SavedUsecase

type SavedUsecase interface {
	Save(ctx context.Context, req dto.SaveImageRequest) error
	Unsave(ctx context.Context, req dto.UnsaveImageRequest) error
	List(ctx context.Context, req dto.SavedPostsRequest) (dto.SavedPostsResponse, error)
}

var _ SavedUsecase = &SavedUsecaseImpl{}

type SavedUsecaseImpl struct {
	Cfg *config.Config
	DB  *gorm.DB

	SavedRepository repository.SavedRepository
	ImageRepository repository.ImageRepository

	MediaUsecase mediausecase.MediaUsecase
}

func NewSavedUsecase(
	Config *config.Config,
	DB *gorm.DB,

	SavedRepository repository.SavedRepository,
	ImageRepository repository.ImageRepository,
	MediaUsecase mediausecase.MediaUsecase,
) *SavedUsecaseImpl {
	return &SavedUsecaseImpl{
		Cfg: Config,
		DB:  DB,

		SavedRepository: SavedRepository,
		ImageRepository: ImageRepository,

		MediaUsecase: MediaUsecase,
	}
}
