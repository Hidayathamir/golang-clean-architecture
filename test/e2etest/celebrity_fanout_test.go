package e2etest

import (
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/consumergroup"
	"github.com/stretchr/testify/require"
)

// countNewPostRows counts persisted new_post rows for one follower/author
// pair (all images when imageID is 0).
func countNewPostRows(t *testing.T, followerID, actorID, imageID int64) int64 {
	t.Helper()
	var n int64
	q := db.Unscoped().Model(&entity.Notification{}).
		Where("user_id = ? AND actor_id = ? AND type = ?", followerID, actorID, entity.NotificationTypeNewPost)
	if imageID != 0 {
		q = q.Where("image_id = ?", imageID)
	}
	require.NoError(t, q.Count(&n).Error)
	return n
}

// followerCount reads the maintained counter straight from user_stats.
func celebFollowerCount(userID int64) int {
	stat := entity.UserStat{}
	err := db.Where("user_id = ?", userID).First(&stat).Error
	if err != nil {
		return -1
	}
	return stat.FollowerCount
}

// makeCelebrity waits for the follow-stats consumer to settle at 1, then
// bumps the counter to the production threshold. No follow of this author
// may happen after the bump or the batch reconcile resets the counter.
func makeCelebrity(t *testing.T, authorID int64) {
	t.Helper()

	eventually(t, func() bool { return celebFollowerCount(authorID) >= 1 })

	res := db.Exec(
		"INSERT INTO user_stats (user_id, follower_count, following_count, created_at, updated_at) VALUES (?, 10000, 0, now(), now()) ON CONFLICT (user_id) DO UPDATE SET follower_count = 10000, updated_at = now()",
		authorID)
	require.Nil(t, res.Error)
	require.Equal(t, int64(1), res.RowsAffected)
	require.Equal(t, 10000, celebFollowerCount(authorID), "threshold bump must read back before upload")
}

// waitConsumerProcessed polls until the notify-followers consumer has
// processed a message at/after before, then drains the outbox. A quiet DB
// alone could pass before the consumer runs; the idempotency marker is the
// barrier that the write path actually executed.
func waitConsumerProcessed(t *testing.T, before time.Time) {
	t.Helper()

	eventually(t, func() bool {
		var n int64
		err := db.Model(&entity.MessageIdempotency{}).
			Where("consumer_group = ? AND processed_at >= ?", consumergroup.ImageUploadedNotifyFollowers, before).
			Count(&n).Error
		return err == nil && n > 0
	})
	WaitForAsyncEventsToDrain()
}

func findNotification(list dto.NotificationsResponse, imageID int64) *dto.NotificationResponse {
	for i := range list.Data {
		if list.Data[i].ImageID == imageID && list.Data[i].Type == entity.NotificationTypeNewPost {
			return &list.Data[i]
		}
	}
	return nil
}

func TestNormalAuthorFanoutRow(t *testing.T) {
	ClearAll()

	authorToken := registerAndLoginUser(t, "norm_author", "password1234", "Norm Author")
	followerToken := registerAndLoginUser(t, "norm_follower", "password1234", "Norm Follower")
	author := getUserByUsername(t, "norm_author")
	follower := getUserByUsername(t, "norm_follower")

	followUser(t, followerToken, author.ID)
	imageID := uploadImageWithCaption(t, authorToken, "Normal post")

	before := time.Now().Add(-time.Minute)
	waitConsumerProcessed(t, before)

	// The row must exist in the DB (push-on-write regression proof).
	require.Equal(t, int64(1), countNewPostRows(t, follower.ID, author.ID, imageID))

	list := listNotifications(t, followerToken, 10)
	item := findNotification(list, imageID)
	require.NotNil(t, item, "normal post must appear in follower list")
	require.Positive(t, item.ID, "normal fan-out uses positive row ids")
	require.Equal(t, author.ID, item.ActorID)
	require.False(t, item.IsRead)
	require.Equal(t, int64(1), getUnreadCount(t, followerToken))
}

func TestCelebrityFanoutPullAndZeroRows(t *testing.T) {
	ClearAll()

	authorToken := registerAndLoginUser(t, "celeb_author", "password1234", "Celeb Author")
	followerToken := registerAndLoginUser(t, "celeb_follower", "password1234", "Celeb Follower")
	author := getUserByUsername(t, "celeb_author")
	follower := getUserByUsername(t, "celeb_follower")

	followUser(t, followerToken, author.ID)
	makeCelebrity(t, author.ID)

	before := time.Now()
	imageID := uploadImageWithCaption(t, authorToken, "Celebrity post")
	waitConsumerProcessed(t, before)

	// Write-skip proof: consumer ran, yet zero rows were persisted.
	require.Zero(t, countNewPostRows(t, follower.ID, author.ID, imageID))
	require.Zero(t, countNewPostRows(t, follower.ID, author.ID, 0))

	// Read-pull proof: the post still surfaces in the follower list.
	eventually(t, func() bool {
		return findNotification(listNotifications(t, followerToken, 10), imageID) != nil
	})
	item := findNotification(listNotifications(t, followerToken, 10), imageID)
	require.NotNil(t, item)
	require.Equal(t, -imageID, item.ID, "pull items use negative synthetic ids")
	require.Equal(t, author.ID, item.ActorID)
	require.Equal(t, "Celeb Author", item.ActorName)
	require.False(t, item.IsRead)
	require.Equal(t, int64(1), getUnreadCount(t, followerToken), "unseen celebrity posts count as unread")
}

func TestCelebrityMarkReadFlow(t *testing.T) {
	ClearAll()

	authorToken := registerAndLoginUser(t, "celeb_read_author", "password1234", "Celeb Reader")
	followerToken := registerAndLoginUser(t, "celeb_read_follower", "password1234", "Celeb Fan")
	author := getUserByUsername(t, "celeb_read_author")
	follower := getUserByUsername(t, "celeb_read_follower")

	followUser(t, followerToken, author.ID)
	makeCelebrity(t, author.ID)

	imageID1 := uploadImageWithCaption(t, authorToken, "Celebrity post one")
	before := time.Now().Add(-time.Minute)
	waitConsumerProcessed(t, before)
	require.Zero(t, countNewPostRows(t, follower.ID, author.ID, imageID1))

	// Mark the pull item read via its synthetic id.
	markNotificationRead(t, followerToken, -imageID1)

	eventually(t, func() bool {
		item := findNotification(listNotifications(t, followerToken, 10), imageID1)
		return item != nil && item.IsRead
	})
	require.Equal(t, int64(0), getUnreadCount(t, followerToken))

	// A second post is unread again; the first stays read. Ensure distinct
	// timestamps so the watermark comparison is strict.
	before = time.Now()
	imageID2 := uploadImageWithCaption(t, authorToken, "Celebrity post two")
	waitConsumerProcessed(t, before)
	require.Zero(t, countNewPostRows(t, follower.ID, author.ID, imageID2))

	eventually(t, func() bool {
		item := findNotification(listNotifications(t, followerToken, 10), imageID2)
		return item != nil && !item.IsRead
	})
	require.Equal(t, int64(1), getUnreadCount(t, followerToken))

	// Mark-all clears the second post too, still with zero DB rows.
	markAllNotificationsRead(t, followerToken)
	require.Equal(t, int64(0), getUnreadCount(t, followerToken))
	item2 := findNotification(listNotifications(t, followerToken, 10), imageID2)
	require.NotNil(t, item2)
	require.True(t, item2.IsRead)
	require.Zero(t, countNewPostRows(t, follower.ID, author.ID, 0))
}
