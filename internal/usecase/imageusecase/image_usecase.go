package imageusecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/search"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/hashtagusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/mediausecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/notifusecase"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockUsecaseImage.go -pkg=mock . ImageUsecase

type ImageUsecase interface {
	PresignUpload(ctx context.Context, req dto.PresignUploadImageRequest) (dto.PresignUploadImageResponse, error)
	ConfirmUpload(ctx context.Context, req dto.ConfirmUploadImageRequest) (dto.ImageResponse, error)
	Like(ctx context.Context, req dto.LikeImageRequest) error
	Comment(ctx context.Context, req dto.CommentImageRequest) error
	LikeComment(ctx context.Context, req dto.LikeCommentRequest) (dto.CommentLikeResponse, error)
	UnlikeComment(ctx context.Context, req dto.UnlikeCommentRequest) (dto.CommentLikeResponse, error)
	GetImage(ctx context.Context, req dto.GetImageRequest) (dto.ImageResponse, error)
	GetFeed(ctx context.Context, req dto.FeedRequest) (dto.FeedResponse, error)
	GetUserImages(ctx context.Context, req dto.UserImagesRequest) (dto.UserImagesResponse, error)
	GetTaggedImages(ctx context.Context, req dto.TaggedImagesRequest) (dto.TaggedImagesResponse, error)
	Explore(ctx context.Context, req dto.ExploreRequest) (dto.ExploreResponse, error)
	SearchImages(ctx context.Context, req dto.SearchImagesRequest) (dto.SearchImagesResponse, error)
	DeleteImage(ctx context.Context, req dto.DeleteImageRequest) error
	UpdateImage(ctx context.Context, req dto.UpdateImageRequest) error
	Unlike(ctx context.Context, req dto.UnlikeImageRequest) error
	DeleteImageComment(ctx context.Context, req dto.DeleteImageCommentRequest) error
	UpdateImageComment(ctx context.Context, req dto.UpdateImageCommentRequest) error
	GetLike(ctx context.Context, req dto.GetLikeRequest) (dto.LikesResponse, error)
	GetComment(ctx context.Context, req dto.GetCommentRequest) (dto.CommentsResponse, error)
	NotifyFollowerOnUpload(ctx context.Context, req dto.NotifyFollowerOnUploadRequest) error
	SyncImageToElasticsearch(ctx context.Context, req dto.SyncImageToElasticsearchRequest) error
	NotifyUserImageCommented(ctx context.Context, req dto.NotifyUserImageCommentedRequest) error
	BatchUpdateImageCommentCount(ctx context.Context, req dto.BatchUpdateImageCommentCountRequest) error
	NotifyUserImageLiked(ctx context.Context, req dto.NotifyUserImageLikedRequest) error
	BatchUpdateImageLikeCount(ctx context.Context, req dto.BatchUpdateImageLikeCountRequest) error
	CleanupDeletedImageStorage(ctx context.Context, req dto.CleanupDeletedImageStorageRequest) error
	SyncMentions(ctx context.Context, req dto.SyncMentionsRequest) error
}

var _ ImageUsecase = &ImageUsecaseImpl{}

type ImageUsecaseImpl struct {
	Cfg *config.Config
	DB  *gorm.DB

	ImageRepository       repository.ImageRepository
	ImageTagRepository    repository.ImageTagRepository
	LikeRepository        repository.LikeRepository
	CommentRepository     repository.CommentRepository
	CommentLikeRepository repository.CommentLikeRepository
	FollowRepository      repository.FollowRepository
	UserRepository        repository.UserRepository
	UserStatRepository    repository.UserStatRepository
	RepostRepository      repository.RepostRepository

	ImageProducer messaging.ImageProducer
	NotifProducer messaging.NotifProducer

	ImageStorage storage.ImageStorage

	ImageSearch search.ImageSearch

	NotifUsecase   notifusecase.NotifUsecase
	HashtagUsecase hashtagusecase.HashtagUsecase

	MediaUsecase mediausecase.MediaUsecase
}

func NewImageUsecase(
	Config *config.Config,
	DB *gorm.DB,

	ImageRepository repository.ImageRepository,
	ImageTagRepository repository.ImageTagRepository,
	LikeRepository repository.LikeRepository,
	CommentRepository repository.CommentRepository,
	CommentLikeRepository repository.CommentLikeRepository,
	FollowRepository repository.FollowRepository,
	UserRepository repository.UserRepository,
	UserStatRepository repository.UserStatRepository,
	RepostRepository repository.RepostRepository,

	ImageProducer messaging.ImageProducer,
	NotifProducer messaging.NotifProducer,

	ImageStorage storage.ImageStorage,

	ImageSearch search.ImageSearch,

	NotifUsecase notifusecase.NotifUsecase,
	HashtagUsecase hashtagusecase.HashtagUsecase,
	MediaUsecase mediausecase.MediaUsecase,
) *ImageUsecaseImpl {
	return &ImageUsecaseImpl{
		Cfg: Config,
		DB:  DB,

		ImageRepository:       ImageRepository,
		ImageTagRepository:    ImageTagRepository,
		LikeRepository:        LikeRepository,
		CommentRepository:     CommentRepository,
		CommentLikeRepository: CommentLikeRepository,
		FollowRepository:      FollowRepository,
		UserRepository:        UserRepository,
		UserStatRepository:    UserStatRepository,
		RepostRepository:      RepostRepository,

		ImageProducer: ImageProducer,
		NotifProducer: NotifProducer,

		ImageStorage: ImageStorage,

		ImageSearch: ImageSearch,

		NotifUsecase:   NotifUsecase,
		HashtagUsecase: HashtagUsecase,

		MediaUsecase: MediaUsecase,
	}
}
