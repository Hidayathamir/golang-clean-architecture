package route

import (
	"context"
	"sync"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/converter"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dependency_injection"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/consumergroup"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/topic"
	"github.com/twmb/franz-go/pkg/kgo"
)

func Setup(ctx context.Context, cfg *config.Config, producer *kgo.Client, consumers *dependency_injection.Consumers, usecases *dependency_injection.Usecases, wg *sync.WaitGroup) {
	wg.Go(func() {
		consumerGroup := consumergroup.UserFollowedNotifyUser
		_topic := topic.UserFollowed
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.UserConsumer.NotifyUserBeingFollowed)
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageUploadedNotifyFollowers
		_topic := topic.ImageUploaded
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.NotifyFollowerOnUpload)
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageUploadedSyncSearch
		_topic := topic.ImageUploaded
		handler := consumers.ImageConsumer.SyncImageToElasticsearch
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageLikedNotifyOwner
		_topic := topic.ImageLiked
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.NotifyUserImageLiked)
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageCommentedNotifyOwner
		_topic := topic.ImageCommented
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.NotifyUserImageCommented)
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageDeletedCleanupStorage
		_topic := topic.ImageDeleted
		handler := consumers.ImageConsumer.CleanupDeletedImageStorage
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageUpdatedSyncSearch
		_topic := topic.ImageUpdated
		handler := consumers.ImageConsumer.SyncImageToElasticsearch
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageDeletedSyncSearch
		_topic := topic.ImageDeleted
		handler := consumers.ImageConsumer.SyncImageToElasticsearch
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.MentionSyncNotify
		_topic := topic.Mention
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.SyncMentions)
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.NotifLog
		_topic := topic.Notif
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.NotifConsumer.Notify)
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.EmailVerificationSend
		_topic := topic.EmailVerification
		handler := messaging.IdempotencyHandlerSinglePostInsert(usecases.IdempotencyUsecase, consumerGroup, consumers.EmailConsumer.SendVerificationEmail)
		messaging.ConsumeEventSingle(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.UserFollowedBatchStats
		_topic := topic.UserFollowed
		handler := messaging.IdempotencyHandlerBatch(usecases.IdempotencyUsecase, consumerGroup, consumers.UserConsumer.BatchUpdateUserFollowStats)
		handler = messaging.QuarantineInvalidBatch(producer, _topic, consumerGroup, converter.ValidateUserFollowedEventRecord, handler)
		messaging.ConsumeEventBatch(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageLikedBatchCount
		_topic := topic.ImageLiked
		handler := messaging.IdempotencyHandlerBatch(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.BatchUpdateImageLikeCount)
		handler = messaging.QuarantineInvalidBatch(producer, _topic, consumerGroup, converter.ValidateImageLikedEventRecord, handler)
		messaging.ConsumeEventBatch(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageCommentedBatchCount
		_topic := topic.ImageCommented
		handler := messaging.IdempotencyHandlerBatch(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.BatchUpdateImageCommentCount)
		handler = messaging.QuarantineInvalidBatch(producer, _topic, consumerGroup, converter.ValidateImageCommentedEventRecord, handler)
		messaging.ConsumeEventBatch(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.UserFollowedNotifyUserRetry
		_topic := topic.UserFollowed
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.UserConsumer.NotifyUserBeingFollowed)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageUploadedNotifyFollowersRetry
		_topic := topic.ImageUploaded
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.NotifyFollowerOnUpload)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageUploadedSyncSearchRetry
		_topic := topic.ImageUploaded
		handler := consumers.ImageConsumer.SyncImageToElasticsearch
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageLikedNotifyOwnerRetry
		_topic := topic.ImageLiked
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.NotifyUserImageLiked)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageCommentedNotifyOwnerRetry
		_topic := topic.ImageCommented
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.NotifyUserImageCommented)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageDeletedCleanupStorageRetry
		_topic := topic.ImageDeleted
		handler := consumers.ImageConsumer.CleanupDeletedImageStorage
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageUpdatedSyncSearchRetry
		_topic := topic.ImageUpdated
		handler := consumers.ImageConsumer.SyncImageToElasticsearch
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageDeletedSyncSearchRetry
		_topic := topic.ImageDeleted
		handler := consumers.ImageConsumer.SyncImageToElasticsearch
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.MentionSyncNotifyRetry
		_topic := topic.Mention
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.SyncMentions)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.NotifLogRetry
		_topic := topic.Notif
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.NotifConsumer.Notify)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.EmailVerificationSendRetry
		_topic := topic.EmailVerification
		handler := messaging.IdempotencyHandlerSinglePostInsert(usecases.IdempotencyUsecase, consumerGroup, consumers.EmailConsumer.SendVerificationEmail)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.UserFollowedBatchStatsRetry
		_topic := topic.UserFollowed
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.UserConsumer.UpdateUserFollowStats)
		handler = messaging.ValidateRetry(converter.ValidateUserFollowedEventRecord, handler)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageLikedBatchCountRetry
		_topic := topic.ImageLiked
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.UpdateImageLikeCount)
		handler = messaging.ValidateRetry(converter.ValidateImageLikedEventRecord, handler)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})

	wg.Go(func() {
		consumerGroup := consumergroup.ImageCommentedBatchCountRetry
		_topic := topic.ImageCommented
		handler := messaging.IdempotencyHandlerSingle(usecases.IdempotencyUsecase, consumerGroup, consumers.ImageConsumer.UpdateImageCommentCount)
		handler = messaging.ValidateRetry(converter.ValidateImageCommentedEventRecord, handler)
		messaging.ConsumeEventRetry(ctx, cfg, producer, consumerGroup, _topic, handler)
	})
}
