package e2etest

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/consumergroup"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// produceWithKey publishes one raw record with an explicit idempotency key.
func produceWithKey(t *testing.T, topic string, payload []byte, key string) *kgo.Record {
	t.Helper()
	// The reason the host test connects to the published dev port is because the containers advertise kafka:29092, which only resolves inside Compose.
	seed := "127.0.0.1:39093"
	client, err := kgo.NewClient(kgo.SeedBrokers(seed), kgo.AllowAutoTopicCreation())
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rec := &kgo.Record{Topic: topic, Value: payload, Headers: []kgo.RecordHeader{{Key: "x-idempotency-key", Value: []byte(key)}}}
	require.NoError(t, client.ProduceSync(ctx, rec).FirstErr())
	return rec
}

func requireLikeDelivery(t *testing.T, records ...*kgo.Record) {
	t.Helper()
	WaitForAsyncEventsToDrain()
	report, err := consumerReport()
	require.NoError(t, err)
	for _, rec := range records {
		consumed := false
		for _, line := range strings.Split(report, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 6 || fields[0] != consumergroup.ImageLikedNotifyOwner || fields[1] != rec.Topic || fields[2] != strconv.Itoa(int(rec.Partition)) {
				continue
			}
			offset, err := strconv.ParseInt(fields[3], 10, 64)
			require.NoError(t, err)
			consumed = offset > rec.Offset
			break
		}
		require.True(t, consumed, "notification group has not committed partition %d offset %d", rec.Partition, rec.Offset)
	}
}

func countLikeNotifications(t *testing.T, userID int64) int {
	t.Helper()
	var c int64
	require.NoError(t, db.Model(&entity.Notification{}).Where("user_id = ? AND type = ?", userID, entity.NotificationTypeLike).Count(&c).Error)
	return int(c)
}

func countDedupeRows(t *testing.T, key string) int {
	t.Helper()
	var c int64
	require.NoError(t, db.Model(&entity.MessageIdempotency{}).Where("idempotency_key = ? AND consumer_group = ?", key, consumergroup.ImageLikedNotifyOwner).Count(&c).Error)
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

	bad, err := json.Marshal(dto.ImageLikedEvent{UserID: userB.ID, ImageID: 424242})
	require.NoError(t, err)
	failed := produceWithKey(t, "image.liked", bad, key)
	requireLikeDelivery(t, failed)
	require.Equal(t, 0, countDedupeRows(t, key), "failed handler must not leave a dedupe row")

	img := entity.Image{UserID: userA.ID, URL: "https://example.com/idemtx.jpg", Caption: "idemtx probe"}
	require.NoError(t, db.Create(&img).Error)
	good, err := json.Marshal(dto.ImageLikedEvent{UserID: userB.ID, ImageID: img.ID})
	require.NoError(t, err)
	before := countLikeNotifications(t, userA.ID)
	first := produceWithKey(t, "image.liked", good, key)
	second := produceWithKey(t, "image.liked", good, key)
	requireLikeDelivery(t, first, second)
	require.Equal(t, 1, countDedupeRows(t, key))
	require.Equal(t, before+1, countLikeNotifications(t, userA.ID), "duplicate delivery must be processed once")
}
