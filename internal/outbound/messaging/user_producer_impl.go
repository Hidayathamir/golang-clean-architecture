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

func (p *UserProducerImpl) SendUserFollowed(ctx context.Context, db *gorm.DB, event *dto.UserFollowedEvent) error {
	// The reason the key is the followed user is because that user is
	// whose follower count and follow notification this event changes.
	// The reason the event ID is not used is because unfollow events carry
	// ID 0 and would all pin to one partition.
	err := p.send(ctx, db, topic.UserFollowed, event, strconv.FormatInt(event.FollowingID, 10))
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*UserProducerImpl).SendUserFollowed")
	}
	return nil
}

func (p *UserProducerImpl) send(ctx context.Context, db *gorm.DB, topicName topic.Topic, event any, key string) error {
	if !p.Cfg.GetKafkaProducerEnabled() {
		logkit.Logger.WithContext(ctx).Warn("Kafka producer is disabled")
		return nil
	}

	value, err := json.Marshal(event)
	if err != nil {
		return errkit.AddFuncName(err, "messaging.(*UserProducerImpl).send")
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
		return errkit.AddFuncName(err, "messaging.(*UserProducerImpl).send")
	}

	logkit.Logger.WithContext(ctx).WithField("topic", topicName.Primary).Debug("outbox record inserted")

	return nil
}
