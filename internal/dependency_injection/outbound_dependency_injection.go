package dependency_injection

import (
	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/cache"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/email"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/search"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/elastic/go-elasticsearch/v8"
	"github.com/redis/go-redis/v9"
)

type Caches struct {
	UserCache                  cache.UserCache
	ChatNotificationPublisher  cache.ChatNotificationPublisher
	NotifNotificationPublisher cache.NotifNotificationPublisher
}

func SetupCaches(redisClient *redis.Client) *Caches {
	var userCache cache.UserCache
	userCache = cache.NewUserCache(redisClient)
	userCache = cache.NewUserCacheMwLogger(userCache)

	var chatNotificationPublisher cache.ChatNotificationPublisher
	chatNotificationPublisher = cache.NewChatNotificationPublisher(redisClient)
	chatNotificationPublisher = cache.NewChatNotificationPublisherMwLogger(chatNotificationPublisher)

	var notifNotificationPublisher cache.NotifNotificationPublisher
	notifNotificationPublisher = cache.NewNotifNotificationPublisher(redisClient)
	notifNotificationPublisher = cache.NewNotifNotificationPublisherMwLogger(notifNotificationPublisher)

	return &Caches{
		UserCache:                  userCache,
		ChatNotificationPublisher:  chatNotificationPublisher,
		NotifNotificationPublisher: notifNotificationPublisher,
	}
}

type Messagings struct {
	UserProducer  messaging.UserProducer
	ImageProducer messaging.ImageProducer
	NotifProducer messaging.NotifProducer
	EmailProducer messaging.EmailProducer
}

func SetupMessagings(cfg *config.Config, repositories *Repositories) *Messagings {
	var userProducer messaging.UserProducer
	userProducer = messaging.NewUserProducer(cfg, repositories.OutboxRepository)
	userProducer = messaging.NewUserProducerMwLogger(userProducer)

	var imageProducer messaging.ImageProducer
	imageProducer = messaging.NewImageProducer(cfg, repositories.OutboxRepository)
	imageProducer = messaging.NewImageProducerMwLogger(imageProducer)

	var notifProducer messaging.NotifProducer
	notifProducer = messaging.NewNotifProducer(cfg, repositories.OutboxRepository)
	notifProducer = messaging.NewNotifProducerMwLogger(notifProducer)

	var emailProducer messaging.EmailProducer
	emailProducer = messaging.NewEmailProducer(cfg, repositories.OutboxRepository)
	emailProducer = messaging.NewEmailProducerMwLogger(emailProducer)

	return &Messagings{
		UserProducer:  userProducer,
		ImageProducer: imageProducer,
		NotifProducer: notifProducer,
		EmailProducer: emailProducer,
	}
}

type Repositories struct {
	UserRepository         repository.UserRepository
	NotificationRepository repository.NotificationRepository
	UserStatRepository     repository.UserStatRepository
	ImageRepository        repository.ImageRepository
	ImageTagRepository     repository.ImageTagRepository
	LikeRepository         repository.LikeRepository
	CommentRepository      repository.CommentRepository
	CommentLikeRepository  repository.CommentLikeRepository
	FollowRepository       repository.FollowRepository
	OutboxRepository       repository.OutboxRepository
	IdempotencyRepository  repository.IdempotencyRepository
	ChatRepository         repository.ChatRepository
	StoryRepository        repository.StoryRepository
	StoryViewRepository    repository.StoryViewRepository
	SavedRepository        repository.SavedRepository
	RepostRepository       repository.RepostRepository
	HashtagRepository      repository.HashtagRepository
}

func SetupRepositories(cfg *config.Config) *Repositories {
	var userRepository repository.UserRepository
	userRepository = repository.NewUserRepository(cfg)
	userRepository = repository.NewUserRepositoryMwLogger(userRepository)

	var notificationRepository repository.NotificationRepository
	notificationRepository = repository.NewNotificationRepository(cfg)
	notificationRepository = repository.NewNotificationRepositoryMwLogger(notificationRepository)

	var userStatRepository repository.UserStatRepository
	userStatRepository = repository.NewUserStatRepository(cfg)
	userStatRepository = repository.NewUserStatRepositoryMwLogger(userStatRepository)

	var imageRepository repository.ImageRepository
	imageRepository = repository.NewImageRepository(cfg)
	imageRepository = repository.NewImageRepositoryMwLogger(imageRepository)

	var imageTagRepository repository.ImageTagRepository
	imageTagRepository = repository.NewImageTagRepository(cfg)
	imageTagRepository = repository.NewImageTagRepositoryMwLogger(imageTagRepository)

	var likeRepository repository.LikeRepository
	likeRepository = repository.NewLikeRepository(cfg)
	likeRepository = repository.NewLikeRepositoryMwLogger(likeRepository)

	var commentRepository repository.CommentRepository
	commentRepository = repository.NewCommentRepository(cfg)
	commentRepository = repository.NewCommentRepositoryMwLogger(commentRepository)

	var commentLikeRepository repository.CommentLikeRepository
	commentLikeRepository = repository.NewCommentLikeRepository(cfg)
	commentLikeRepository = repository.NewCommentLikeRepositoryMwLogger(commentLikeRepository)

	var followRepository repository.FollowRepository
	followRepository = repository.NewFollowRepository(cfg)
	followRepository = repository.NewFollowRepositoryMwLogger(followRepository)

	var outboxRepository repository.OutboxRepository
	outboxRepository = repository.NewOutboxRepository(cfg)
	outboxRepository = repository.NewOutboxRepositoryMwLogger(outboxRepository)

	var idempotencyRepository repository.IdempotencyRepository
	idempotencyRepository = repository.NewIdempotencyRepository(cfg)
	idempotencyRepository = repository.NewIdempotencyRepositoryMwLogger(idempotencyRepository)

	var chatRepository repository.ChatRepository
	chatRepository = repository.NewChatRepository(cfg)
	chatRepository = repository.NewChatRepositoryMwLogger(chatRepository)

	var storyRepository repository.StoryRepository
	storyRepository = repository.NewStoryRepository(cfg)
	storyRepository = repository.NewStoryRepositoryMwLogger(storyRepository)
	var storyViewRepository repository.StoryViewRepository
	storyViewRepository = repository.NewStoryViewRepository(cfg)
	storyViewRepository = repository.NewStoryViewRepositoryMwLogger(storyViewRepository)

	var savedRepository repository.SavedRepository
	savedRepository = repository.NewSavedRepository(cfg)
	savedRepository = repository.NewSavedRepositoryMwLogger(savedRepository)

	var hashtagRepository repository.HashtagRepository
	hashtagRepository = repository.NewHashtagRepository(cfg)
	hashtagRepository = repository.NewHashtagRepositoryMwLogger(hashtagRepository)

	var repostRepository repository.RepostRepository
	repostRepository = repository.NewRepostRepository(cfg)
	repostRepository = repository.NewRepostRepositoryMwLogger(repostRepository)

	return &Repositories{
		UserRepository:         userRepository,
		NotificationRepository: notificationRepository,
		UserStatRepository:     userStatRepository,
		ImageRepository:        imageRepository,
		ImageTagRepository:     imageTagRepository,
		LikeRepository:         likeRepository,
		CommentRepository:      commentRepository,
		CommentLikeRepository:  commentLikeRepository,
		FollowRepository:       followRepository,
		OutboxRepository:       outboxRepository,
		IdempotencyRepository:  idempotencyRepository,
		ChatRepository:         chatRepository,
		StoryRepository:        storyRepository,
		StoryViewRepository:    storyViewRepository,
		SavedRepository:        savedRepository,
		RepostRepository:       repostRepository,
		HashtagRepository:      hashtagRepository,
	}
}

type Searches struct {
	ImageSearch search.ImageSearch
}

func SetupSearches(elasticsearchClient *elasticsearch.Client) *Searches {
	var imageSearch search.ImageSearch
	imageSearch = search.NewImageSearch(elasticsearchClient)
	imageSearch = search.NewImageSearchMwLogger(imageSearch)

	return &Searches{
		ImageSearch: imageSearch,
	}
}

type Storages struct {
	ImageStorage storage.ImageStorage
	StoryStorage storage.StoryStorage
	MediaStorage storage.MediaStorage
}

func SetupStorages(cfg *config.Config, awsS3Client *s3.Client) *Storages {
	var imageStorage storage.ImageStorage
	imageStorage = storage.NewImageStorage(cfg, awsS3Client)
	imageStorage = storage.NewImageStorageMwLogger(imageStorage)

	var storyStorage storage.StoryStorage
	storyStorage = storage.NewStoryStorage(cfg, awsS3Client)
	storyStorage = storage.NewStoryStorageMwLogger(storyStorage)

	var mediaStorage storage.MediaStorage
	mediaStorage = storage.NewMediaStorage(cfg, awsS3Client)
	mediaStorage = storage.NewMediaStorageMwLogger(mediaStorage)

	return &Storages{
		ImageStorage: imageStorage,
		StoryStorage: storyStorage,
		MediaStorage: mediaStorage,
	}
}

type Emails struct {
	UserEmailSender email.UserEmailSender
}

func SetupEmails(cfg *config.Config) *Emails {
	var userEmailSender email.UserEmailSender
	userEmailSender = email.NewUserEmailSender(cfg)
	userEmailSender = email.NewUserEmailSenderMwLogger(userEmailSender)

	return &Emails{
		UserEmailSender: userEmailSender,
	}
}
