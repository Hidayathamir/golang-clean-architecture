package dependency_injection

import (
	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/chatusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/hashtagusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/idempotencyusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/imageusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/mediausecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/notifusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/repostusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/savedusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/storyusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/userusecase"
	"gorm.io/gorm"
)

type Usecases struct {
	UserUsecase        userusecase.UserUsecase
	ImageUsecase       imageusecase.ImageUsecase
	NotifUsecase       notifusecase.NotifUsecase
	IdempotencyUsecase idempotencyusecase.IdempotencyUsecase
	ChatUsecase        chatusecase.ChatUsecase
	StoryUsecase       storyusecase.StoryUsecase
	SavedUsecase       savedusecase.SavedUsecase
	RepostUsecase      repostusecase.RepostUsecase
	HashtagUsecase     hashtagusecase.HashtagUsecase
	MediaUsecase       mediausecase.MediaUsecase
}

func SetupUsecases(
	cfg *config.Config,
	db *gorm.DB,
	caches *Caches,
	messagings *Messagings,
	repositories *Repositories,
	searches *Searches,
	storages *Storages,
	emails *Emails,
) *Usecases {
	var idempotencyUsecase idempotencyusecase.IdempotencyUsecase
	idempotencyUsecase = idempotencyusecase.NewIdempotencyUsecase(cfg, db, repositories.IdempotencyRepository)
	idempotencyUsecase = idempotencyusecase.NewIdempotencyUsecaseMwLogger(idempotencyUsecase)

	var mediaUsecase mediausecase.MediaUsecase
	mediaUsecase = mediausecase.NewMediaUsecase(cfg, storages.MediaStorage)
	mediaUsecase = mediausecase.NewMediaUsecaseMwLogger(mediaUsecase)

	var notifUsecase notifusecase.NotifUsecase
	notifUsecase = notifusecase.NewNotifUsecase(cfg, db, repositories.NotificationRepository, repositories.UserRepository, caches.NotifNotificationPublisher, repositories.ImageRepository)
	notifUsecase = notifusecase.NewNotifUsecaseMwLogger(notifUsecase)

	var userUsecase userusecase.UserUsecase
	userUsecase = userusecase.NewUserUsecase(cfg, db, repositories.UserRepository, repositories.UserStatRepository, repositories.FollowRepository, messagings.UserProducer, messagings.NotifProducer, messagings.EmailProducer, emails.UserEmailSender, caches.UserCache, notifUsecase, mediaUsecase)
	userUsecase = userusecase.NewUserUsecaseMwLogger(userUsecase)

	var hashtagUsecase hashtagusecase.HashtagUsecase
	hashtagUsecase = hashtagusecase.NewHashtagUsecase(cfg, db, repositories.HashtagRepository, mediaUsecase)
	hashtagUsecase = hashtagusecase.NewHashtagUsecaseMwLogger(hashtagUsecase)

	var imageUsecase imageusecase.ImageUsecase
	imageUsecase = imageusecase.NewImageUsecase(cfg, db, repositories.ImageRepository, repositories.ImageTagRepository, repositories.LikeRepository, repositories.CommentRepository, repositories.CommentLikeRepository, repositories.FollowRepository, repositories.UserRepository, repositories.UserStatRepository, repositories.RepostRepository, messagings.ImageProducer, messagings.NotifProducer, storages.ImageStorage, searches.ImageSearch, notifUsecase, hashtagUsecase, mediaUsecase)
	imageUsecase = imageusecase.NewImageUsecaseMwLogger(imageUsecase)

	var chatUsecase chatusecase.ChatUsecase
	chatUsecase = chatusecase.NewChatUsecase(cfg, db, repositories.ChatRepository, repositories.UserRepository, caches.ChatNotificationPublisher)
	chatUsecase = chatusecase.NewChatUsecaseMwLogger(chatUsecase)

	var storyUsecase storyusecase.StoryUsecase
	storyUsecase = storyusecase.NewStoryUsecase(cfg, db, repositories.StoryRepository, repositories.StoryViewRepository, repositories.UserRepository, storages.StoryStorage, messagings.ImageProducer, mediaUsecase)
	storyUsecase = storyusecase.NewStoryUsecaseMwLogger(storyUsecase)

	var savedUsecase savedusecase.SavedUsecase
	savedUsecase = savedusecase.NewSavedUsecase(cfg, db, repositories.SavedRepository, repositories.ImageRepository, mediaUsecase)
	savedUsecase = savedusecase.NewSavedUsecaseMwLogger(savedUsecase)

	var repostUsecase repostusecase.RepostUsecase
	repostUsecase = repostusecase.NewRepostUsecase(cfg, db, repositories.RepostRepository, repositories.ImageRepository, repositories.UserRepository, mediaUsecase)
	repostUsecase = repostusecase.NewRepostUsecaseMwLogger(repostUsecase)

	return &Usecases{
		UserUsecase:        userUsecase,
		ImageUsecase:       imageUsecase,
		NotifUsecase:       notifUsecase,
		IdempotencyUsecase: idempotencyUsecase,
		ChatUsecase:        chatUsecase,
		StoryUsecase:       storyUsecase,
		SavedUsecase:       savedUsecase,
		RepostUsecase:      repostUsecase,
		HashtagUsecase:     hashtagUsecase,
		MediaUsecase:       mediaUsecase,
	}
}
