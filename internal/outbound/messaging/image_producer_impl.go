package messaging

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/topic"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/telemetry"
	"gorm.io/gorm"
)

func (p *ImageProducerImpl) SendImageUploaded(ctx context.Context, db *gorm.DB, event *dto.ImageUploadedEvent) error {
	// The reason the key is the image id is because upload events for one
	// image then stay on one partition.
	err := p.send(ctx, db, topic.ImageUploaded, event, strconv.FormatInt(event.ID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageUploaded")
	}
	return nil
}

func (p *ImageProducerImpl) SendImageLiked(ctx context.Context, db *gorm.DB, event *dto.ImageLikedEvent) error {
	// The reason the key is the image id is because the batch consumer
	// sums counts over the image aggregate. The reason the event ID is not
	// used is because unlike events carry ID 0 and would all pin to one
	// partition, and like-row ids scatter one image across partitions.
	err := p.send(ctx, db, topic.ImageLiked, event, strconv.FormatInt(event.ImageID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageLiked")
	}
	return nil
}

func (p *ImageProducerImpl) SendImageCommented(ctx context.Context, db *gorm.DB, event *dto.ImageCommentedEvent) error {
	// The reason the key is the image id is because the batch consumer
	// sums counts over the image aggregate.
	err := p.send(ctx, db, topic.ImageCommented, event, strconv.FormatInt(event.ImageID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageCommented")
	}
	return nil
}

func (p *ImageProducerImpl) SendImageUpdated(ctx context.Context, db *gorm.DB, event *dto.ImageUpdatedEvent) error {
	err := p.send(ctx, db, topic.ImageUpdated, event, strconv.FormatInt(event.ID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageUpdated")
	}
	return nil
}

func (p *ImageProducerImpl) SendImageDeleted(ctx context.Context, db *gorm.DB, event *dto.ImageDeletedEvent) error {
	// The reason the key is the image id is because delete cleanup for one
	// image then stays ordered.
	err := p.send(ctx, db, topic.ImageDeleted, event, strconv.FormatInt(event.ID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageDeleted")
	}
	return nil
}

func (p *ImageProducerImpl) SendMentionSync(ctx context.Context, db *gorm.DB, event *dto.MentionSyncEvent) error {
	// The reason the key is the source is because the consumer re-reads
	// current text, so delivery order does not matter, but same-source
	// syncs then serialize for free. The reason SourceType is part of the
	// key is because ids overlap across source types.
	err := p.send(ctx, db, topic.Mention, event, event.SourceType+":"+strconv.FormatInt(event.SourceID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendMentionSync")
	}
	return nil
}

func (p *ImageProducerImpl) send(ctx context.Context, db *gorm.DB, topicName topic.Topic, event any, key string) error {
	if !p.Cfg.GetKafkaProducerEnabled() {
		logkit.Logger.WithContext(ctx).Warn("Kafka producer is disabled")
		return nil
	}

	value, err := json.Marshal(event)
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).send")
	}

	outbox := entity.Outbox{
		Topic:        topicName.Primary,
		Key:          key,
		Payload:      value,
		TraceContext: telemetry.InjectTraceContext(ctx),
		Status:       entity.OutboxStatusPending,
	}

	err = p.OutboxRepository.Insert(ctx, db, &outbox)
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).send")
	}

	logkit.Logger.WithContext(ctx).WithField("topic", topicName.Primary).Debug("outbox record inserted")

	return nil
}
