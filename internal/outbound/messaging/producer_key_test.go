package messaging_test

import (
	"context"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/messaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// captureInsert returns a mock OutboxRepository that records the inserted row
// instead of writing to a database, so tests assert on the outbox contract
// (topic, key, payload) without a live Postgres or Kafka.
func captureInsert(captured **entity.Outbox) *mock.OutboxRepositoryMock {
	return &mock.OutboxRepositoryMock{
		InsertFunc: func(_ context.Context, _ *gorm.DB, outbox *entity.Outbox) error {
			*captured = outbox
			return nil
		},
	}
}

func newProducerConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := config.NewConfig()
	cfg.Set(config.KafkaProducerEnabled, true)
	require.True(t, cfg.GetKafkaProducerEnabled(), "test config must enable the Kafka producer")
	return cfg
}

func TestEmailProducer_SendVerificationEmail_SetsOutboxKey(t *testing.T) {
	var captured *entity.Outbox
	producer := messaging.NewEmailProducer(newProducerConfig(t), captureInsert(&captured))

	err := producer.SendVerificationEmail(context.Background(), nil, &dto.EmailVerificationEvent{
		UserID: 11,
		Email:  "user@example.com",
		Token:  "tok",
	})
	require.NoError(t, err)
	require.NotNil(t, captured, "outbox row must be inserted")
	// The reason the per-user key is asserted is because verification
	// mails for one user then stay ordered and partitioned.
	assert.Equal(t, "11", captured.Key)
}

func TestImageProducer_SetsOutboxKeyPerEvent(t *testing.T) {
	tests := []struct {
		name string
		send func(p messaging.ImageProducer) error
		key  string
	}{
		{
			name: "uploaded keys by image id",
			send: func(p messaging.ImageProducer) error {
				return p.SendImageUploaded(context.Background(), nil, &dto.ImageUploadedEvent{ID: 21, UserID: 5})
			},
			key: "21",
		},
		{
			name: "liked keys by image id, not like row id",
			send: func(p messaging.ImageProducer) error {
				return p.SendImageLiked(context.Background(), nil, &dto.ImageLikedEvent{ID: 99, UserID: 5, ImageID: 21, Count: 1})
			},
			key: "21",
		},
		{
			name: "unlike carries no like id but still keys by image id",
			send: func(p messaging.ImageProducer) error {
				// The reason the key is not the event ID is because Unlike builds the
				// event without ID (imageusecase Unlike), so keying by ID would pin
				// every unlike to partition "0".
				return p.SendImageLiked(context.Background(), nil, &dto.ImageLikedEvent{UserID: 5, ImageID: 21, Count: -1})
			},
			key: "21",
		},
		{
			name: "commented keys by image id",
			send: func(p messaging.ImageProducer) error {
				return p.SendImageCommented(context.Background(), nil, &dto.ImageCommentedEvent{ID: 98, UserID: 5, ImageID: 21, Comment: "hi", Count: 1})
			},
			key: "21",
		},
		{
			name: "updated keys by image id",
			send: func(p messaging.ImageProducer) error {
				return p.SendImageUpdated(context.Background(), nil, &dto.ImageUpdatedEvent{ID: 21})
			},
			key: "21",
		},
		{
			name: "deleted keys by image id",
			send: func(p messaging.ImageProducer) error {
				return p.SendImageDeleted(context.Background(), nil, &dto.ImageDeletedEvent{ID: 21, URL: "s3://x"})
			},
			key: "21",
		},
		{
			name: "mention sync keys by source",
			send: func(p messaging.ImageProducer) error {
				return p.SendMentionSync(context.Background(), nil, &dto.MentionSyncEvent{SourceType: entity.NotificationSourceImage, SourceID: 21})
			},
			key: entity.NotificationSourceImage + ":21",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var captured *entity.Outbox
			producer := messaging.NewImageProducer(newProducerConfig(t), captureInsert(&captured))

			require.NoError(t, tt.send(producer))
			require.NotNil(t, captured, "outbox row must be inserted")
			assert.Equal(t, tt.key, captured.Key)
		})
	}
}

func TestUserProducer_SendUserFollowed_SetsOutboxKey(t *testing.T) {
	tests := []struct {
		name  string
		event *dto.UserFollowedEvent
		key   string
	}{
		{
			name:  "follow keys by following user",
			event: &dto.UserFollowedEvent{ID: 77, FollowerID: 3, FollowingID: 9, Count: 1},
			key:   "9",
		},
		{
			name: "unfollow carries no follow id but still keys by following user",
			// The reason the key is not the event ID is because Unfollow builds
			// the event without ID (userusecase Unfollow), so keying by ID would
			// pin every unfollow to partition "0".
			event: &dto.UserFollowedEvent{FollowerID: 3, FollowingID: 9, Count: -1},
			key:   "9",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var captured *entity.Outbox
			producer := messaging.NewUserProducer(newProducerConfig(t), captureInsert(&captured))

			require.NoError(t, producer.SendUserFollowed(context.Background(), nil, tt.event))
			require.NotNil(t, captured, "outbox row must be inserted")
			assert.Equal(t, tt.key, captured.Key)
		})
	}
}

func TestNotifProducer_SendNotif_SetsOutboxKey(t *testing.T) {
	var captured *entity.Outbox
	producer := messaging.NewNotifProducer(newProducerConfig(t), captureInsert(&captured))

	err := producer.SendNotif(context.Background(), nil, &dto.NotifEvent{UserID: 31, Message: "hello"})
	require.NoError(t, err)
	require.NotNil(t, captured, "outbox row must be inserted")
	// The reason the recipient key is asserted is because a user's
	// notifications then stay on one partition, in order.
	assert.Equal(t, "31", captured.Key)
}
