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
	// Key by image id: upload events for one image stay on one partition.
	err := p.send(ctx, db, topic.ImageUploaded, event, strconv.FormatInt(event.ID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageUploaded")
	}
	return nil
}

func (p *ImageProducerImpl) SendImageLiked(ctx context.Context, db *gorm.DB, event *dto.ImageLikedEvent) error {
	// Key by image id, the aggregate the batch consumer sums counts over.
	// Event ID is unusable: unlike events carry ID 0 and would all pin to
	// one partition, and like-row ids scatter one image across partitions.
	err := p.send(ctx, db, topic.ImageLiked, event, strconv.FormatInt(event.ImageID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageLiked")
	}
	return nil
}

func (p *ImageProducerImpl) SendImageCommented(ctx context.Context, db *gorm.DB, event *dto.ImageCommentedEvent) error {
	// Key by image id, the aggregate the batch consumer sums counts over.
	err := p.send(ctx, db, topic.ImageCommented, event, strconv.FormatInt(event.ImageID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageCommented")
	}
	return nil
}

func (p *ImageProducerImpl) SendImageDeleted(ctx context.Context, db *gorm.DB, event *dto.ImageDeletedEvent) error {
	// Key by image id: delete cleanup for one image stays ordered.
	err := p.send(ctx, db, topic.ImageDeleted, event, strconv.FormatInt(event.ID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*ImageProducerImpl).SendImageDeleted")
	}
	return nil
}

func (p *ImageProducerImpl) SendMentionSync(ctx context.Context, db *gorm.DB, event *dto.MentionSyncEvent) error {
	// Key by source: the consumer re-reads current text, so delivery order
	// does not matter, but same-source syncs serialize for free. SourceType
	// is part of the key because ids overlap across source types.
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
