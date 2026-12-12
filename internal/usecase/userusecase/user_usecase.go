package userusecase

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/cache"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/email"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/notifusecase"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockUsecaseUser.go -pkg=mock . UserUsecase

type UserUsecase interface {
	Verify(ctx context.Context, req dto.VerifyUserRequest) (dto.UserAuth, error)
	Create(ctx context.Context, req dto.RegisterUserRequest) (dto.UserResponse, error)
	VerifyEmail(ctx context.Context, req dto.VerifyEmailRequest) error
	SendEmailVerification(ctx context.Context, req dto.EmailVerificationEvent) error
	Login(ctx context.Context, req dto.LoginUserRequest) (dto.UserLoginResponse, error)
	Current(ctx context.Context, req dto.GetUserRequest) (dto.UserResponse, error)
	GetProfile(ctx context.Context, req dto.GetProfileRequest) (dto.ProfileResponse, error)
	GetFollowers(ctx context.Context, req dto.FollowersRequest) (dto.FollowersResponse, error)
	GetFollowings(ctx context.Context, req dto.FollowingsRequest) (dto.FollowingsResponse, error)
	Update(ctx context.Context, req dto.UpdateUserRequest) (dto.UserResponse, error)
	Follow(ctx context.Context, req dto.FollowUserRequest) error
	Unfollow(ctx context.Context, req dto.UnfollowUserRequest) error
	NotifyUserBeingFollowed(ctx context.Context, req dto.NotifyUserBeingFollowedRequest) error
	BatchUpdateUserFollowStats(ctx context.Context, req dto.BatchUpdateUserFollowStatsRequest) error
}

var _ UserUsecase = &UserUsecaseImpl{}

type UserUsecaseImpl struct {
	Config *config.Config
	DB     *gorm.DB

	// The reason repository
	UserRepository     repository.UserRepository
	UserStatRepository repository.UserStatRepository
	FollowRepository   repository.FollowRepository

	// The reason producer
	UserProducer  messaging.UserProducer
	NotifProducer messaging.NotifProducer
	EmailProducer messaging.EmailProducer

	// The reason storage
	S3Client storage.S3Client

	// The reason email
	EmailSender email.Sender

	// The reason cache
	UserCache cache.UserCache

	// The reason usecase
	NotifUsecase notifusecase.NotifUsecase
}

func NewUserUsecase(
	Cfg *config.Config,
	DB *gorm.DB,

	// The reason repository
	UserRepository repository.UserRepository,
	UserStatRepository repository.UserStatRepository,
	FollowRepository repository.FollowRepository,

	// The reason producer
	UserProducer messaging.UserProducer,
	NotifProducer messaging.NotifProducer,
	EmailProducer messaging.EmailProducer,

	// The reason storage
	S3Client storage.S3Client,

	// The reason email
	EmailSender email.Sender,

	// The reason cache
	UserCache cache.UserCache,

	// The reason usecase
	NotifUsecase notifusecase.NotifUsecase,
) *UserUsecaseImpl {
	return &UserUsecaseImpl{
		Config: Cfg,
		DB:     DB,

		// The reason repository
		UserRepository:     UserRepository,
		UserStatRepository: UserStatRepository,
		FollowRepository:   FollowRepository,

		// The reason producer
		UserProducer:  UserProducer,
		NotifProducer: NotifProducer,
		EmailProducer: EmailProducer,

		// The reason storage
		S3Client: S3Client,

		// The reason email
		EmailSender: EmailSender,

		// The reason cache
		UserCache: UserCache,

		// The reason usecase
		NotifUsecase: NotifUsecase,
	}
}
