package storyusecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/mediausecase"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockUsecaseStory.go -pkg=mock . StoryUsecase

type StoryUsecase interface {
	Create(ctx context.Context, req dto.CreateStoryRequest) (dto.StoryResponse, error)
	List(ctx context.Context, req dto.ListStoriesRequest) (dto.StoriesResponse, error)
	GetByUserID(ctx context.Context, req dto.GetUserStoriesRequest) (dto.UserStoriesResponse, error)
	MarkSeen(ctx context.Context, req dto.MarkStorySeenRequest) error
	GetViewers(ctx context.Context, req dto.StoryViewersRequest) (dto.StoryViewersResponse, error)
	Delete(ctx context.Context, req dto.DeleteStoryRequest) error
}

var _ StoryUsecase = &StoryUsecaseImpl{}

type StoryUsecaseImpl struct {
	Cfg *config.Config
	DB  *gorm.DB

	StoryRepository     repository.StoryRepository
	StoryViewRepository repository.StoryViewRepository
	UserRepository      repository.UserRepository

	StoryStorage  storage.StoryStorage
	ImageProducer messaging.ImageProducer

	MediaUsecase mediausecase.MediaUsecase
}

func NewStoryUsecase(
	Config *config.Config,
	DB *gorm.DB,

	StoryRepository repository.StoryRepository,
	StoryViewRepository repository.StoryViewRepository,
	UserRepository repository.UserRepository,

	StoryStorage storage.StoryStorage,
	ImageProducer messaging.ImageProducer,
	MediaUsecase mediausecase.MediaUsecase,
) *StoryUsecaseImpl {
	return &StoryUsecaseImpl{
		Cfg: Config,
		DB:  DB,

		StoryRepository:     StoryRepository,
		StoryViewRepository: StoryViewRepository,
		UserRepository:      UserRepository,

		StoryStorage:  StoryStorage,
		ImageProducer: ImageProducer,

		MediaUsecase: MediaUsecase,
	}
}
