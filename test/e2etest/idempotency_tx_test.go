package e2etest

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// produceWithKey publishes one raw record with an explicit idempotency key.
func produceWithKey(t *testing.T, topic string, payload []byte, key string) {
	t.Helper()
	// The reason the host test connects to the published dev port is because the containers advertise kafka:29092, which only resolves inside Compose.
	seed := "127.0.0.1:29093"
	if v := strings.TrimSpace(os.Getenv("E2E_KAFKA_BOOTSTRAP")); v != "" {
		seed = v
	}
	client, err := kgo.NewClient(kgo.SeedBrokers(seed), kgo.AllowAutoTopicCreation())
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rec := &kgo.Record{Topic: topic, Value: payload, Headers: []kgo.RecordHeader{{Key: "x-idempotency-key", Value: []byte(key)}}}
	require.NoError(t, client.ProduceSync(ctx, rec).FirstErr())
}

func countLikeNotifications(userID int64) int {
	var c int64
	_ = db.Model(&entity.Notification{}).Where("user_id = ? AND type = ?", userID, entity.NotificationTypeLike).Count(&c).Error
	return int(c)
}

func countDedupeRows(key string) int {
	var c int64
	// Scope to the notify consumer group: the batch-count consumer also
	// dedupes the same topic and treats a missing image as a skip-success.
	_ = db.Model(&entity.MessageIdempotency{}).Where("idempotency_key = ? AND consumer_group = ?", key, "image.liked.notify-owner").Count(&c).Error
	return int(c)
}

// TestIdempotencySameKeyProcessedOnce proves same-transaction dedupe
// end-to-end through the real consumer:
//  1. a failing delivery (nonexistent image) leaves NO dedupe row, so the
//     same key can still execute on redelivery (old code lost it);
//  2. a valid delivery then creates exactly one notification, and a
//     duplicate delivery of the same key creates no second row.
func TestIdempotencySameKeyProcessedOnce(t *testing.T) {
	ClearAll()
	suffix := uuid.NewString()[:8]
	nameA := "idemtxa" + suffix
	nameB := "idemtxb" + suffix
	_ = registerAndLoginUser(t, nameA, "rahasia12345", "Idem A")
	userA := getUserByUsername(t, nameA)
	_ = registerAndLoginUser(t, nameB, "rahasia12345", "Idem B")
	userB := getUserByUsername(t, nameB)

	key := uuid.NewString()

	// Leg 1: failing delivery must roll back the dedupe row.
	bad, err := json.Marshal(dto.ImageLikedEvent{UserID: userB.ID, ImageID: 424242})
	require.NoError(t, err)
	produceWithKey(t, "image.liked", bad, key)
	time.Sleep(4 * time.Second)
	require.Equal(t, 0, countDedupeRows(key), "failed handler must not leave a dedupe row (message would be lost on redelivery)")

	// Leg 2: valid redelivery under the same key executes exactly once.
	img := entity.Image{UserID: userA.ID, URL: "https://example.com/idemtx.jpg", Caption: "idemtx probe"}
	require.NoError(t, db.Create(&img).Error)
	good, err := json.Marshal(dto.ImageLikedEvent{UserID: userB.ID, ImageID: img.ID})
	require.NoError(t, err)
	before := countLikeNotifications(userA.ID)
	produceWithKey(t, "image.liked", good, key)
	produceWithKey(t, "image.liked", good, key) // duplicate delivery
	require.Eventually(t, func() bool {
		return countLikeNotifications(userA.ID) == before+1
	}, 30*time.Second, 500*time.Millisecond, "exactly one notification must be created")
	time.Sleep(3 * time.Second)
	require.Equal(t, before+1, countLikeNotifications(userA.ID), "duplicate delivery must be processed once")
}
