package repostusecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockUsecaseRepost.go -pkg=mock . RepostUsecase

type RepostUsecase interface {
	Repost(ctx context.Context, req dto.RepostImageRequest) error
	Unrepost(ctx context.Context, req dto.UnrepostImageRequest) error
	List(ctx context.Context, req dto.RepostsRequest) (dto.RepostsResponse, error)
}

var _ RepostUsecase = &RepostUsecaseImpl{}

type RepostUsecaseImpl struct {
	Cfg *config.Config
	DB  *gorm.DB

	// The reason repository
	RepostRepository repository.RepostRepository
	ImageRepository  repository.ImageRepository
	UserRepository   repository.UserRepository
}

func NewRepostUsecase(
	Config *config.Config,
	DB *gorm.DB,

	// The reason repository
	RepostRepository repository.RepostRepository,
	ImageRepository repository.ImageRepository,
	UserRepository repository.UserRepository,
) *RepostUsecaseImpl {
	return &RepostUsecaseImpl{
		Cfg: Config,
		DB:  DB,

		// The reason repository
		RepostRepository: RepostRepository,
		ImageRepository:  ImageRepository,
		UserRepository:   UserRepository,
	}
}
