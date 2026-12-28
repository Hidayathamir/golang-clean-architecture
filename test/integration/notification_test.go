package integration_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/imageusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/notifusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/stretchr/testify/require"
)

// pulledFixture makes user 7 follow the popular author 20 but not author 21.
func pulledFixture(t *testing.T) (context.Context, *notifusecase.NotifUsecaseImpl) {
	t.Helper()
	cfg, db := testkit.DisposableSchema(t)
	cfg.Set(config.NotificationsCelebrityFollowerThreshold, 5)
	cfg.Set(config.NotificationsCelebrityRecentDays, 30)
	for _, table := range []string{"images", "notifications", "follows", "user_stats", "users"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING DEFAULTS)").Error)
	}
	for _, id := range []int64{7, 8, 20, 21} {
		require.NoError(t, db.Create(&entity.User{ID: id, Username: "u" + string(rune('a'+id))}).Error)
	}
	require.NoError(t, db.Create(&entity.Follow{ID: 1, FollowerID: 7, FollowingID: 20}).Error)
	require.NoError(t, db.Create(&entity.UserStat{ID: 1, UserID: 20, FollowerCount: 9}).Error)
	require.NoError(t, db.Create(&entity.UserStat{ID: 2, UserID: 21, FollowerCount: 9}).Error)
	return ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7}), &notifusecase.NotifUsecaseImpl{
		Config: cfg, DB: db,
		NotificationRepository: repository.NewNotificationRepository(cfg),
		UserRepository:         repository.NewUserRepository(cfg),
		ImageRepository:        repository.NewImageRepository(cfg),
	}
}

func TestPulledNotificationPagesPostgres(t *testing.T) {
	ctx, u := pulledFixture(t)
	at := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	for _, id := range []int64{8, 9, 10} {
		require.NoError(t, u.DB.Create(&entity.Image{ID: id, UserID: 20, URL: "x", CreatedAt: at}).Error)
	}
	for _, id := range []int64{3, 4} {
		require.NoError(t, u.DB.Create(&entity.Notification{ID: id, UserID: 7, ActorID: 8, Type: entity.NotificationTypeFollow, CreatedAt: at}).Error)
	}
	want := []int64{4, 3, -10, -9, -8}
	for _, limit := range []int{1, 2, 3, 10} {
		got := []int64{}
		page := dto.PageRequest{Limit: limit}
		for range 10 {
			res, err := u.List(ctx, dto.NotificationsRequest{Page: page})
			require.NoError(t, err)
			for _, item := range res.Data {
				got = append(got, item.ID)
			}
			if res.NextCursor == "" {
				break
			}
			page.Cursor = res.NextCursor
		}
		require.Equal(t, want, got, "page size %d", limit)
	}
}

func TestTagNotificationsConvergePostgres(t *testing.T) {
	cfg, db := testkit.DisposableSchema(t)
	for _, table := range []string{"images", "image_tags", "notifications", "users"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING ALL)").Error)
	}
	for _, id := range []int64{7, 8, 9} {
		require.NoError(t, db.Create(&entity.User{ID: id, Username: "u" + string(rune('a'+id)), Email: string(rune('a'+id)) + "@example.com"}).Error)
	}
	image := entity.Image{ID: 1, UserID: 7, URL: "fixture"}
	require.NoError(t, db.Create(&image).Error)
	tags := repository.NewImageTagRepository(cfg)
	ctx := context.Background()
	require.NoError(t, tags.ReplaceImageTags(ctx, db, 1, entity.ImageTagList{{ImageID: 1, TaggedUserID: 8}, {ImageID: 1, TaggedUserID: 9}}))
	pushed := []int64{}
	u := &imageusecase.ImageUsecaseImpl{
		Cfg: cfg, DB: db, ImageRepository: repository.NewImageRepository(cfg), ImageTagRepository: tags,
		UserRepository: repository.NewUserRepository(cfg),
		NotifUsecase: &notifusecase.NotifUsecaseImpl{
			Config: cfg, DB: db, NotificationRepository: repository.NewNotificationRepository(cfg), UserRepository: repository.NewUserRepository(cfg),
			NotifNotificationPublisher: &mock.NotifNotificationPublisherMock{PublishFunc: func(_ context.Context, userID int64, _ dto.NotificationResponse) error {
				pushed = append(pushed, userID)
				return errors.New("redis is down")
			}},
		},
	}
	sync := func(want ...int64) {
		t.Helper()
		require.NoError(t, u.SyncMentions(ctx, dto.SyncMentionsRequest{SourceType: entity.NotificationSourceImage, SourceID: 1}))
		got := []int64{}
		require.NoError(t, db.Model(&entity.Notification{}).Order("user_id").Pluck("user_id", &got).Error)
		require.ElementsMatch(t, want, got)
	}
	sync(8, 9)
	sync(8, 9)
	require.ElementsMatch(t, []int64{8, 9}, pushed, "a replay must not push again")
	require.NoError(t, tags.ReplaceImageTags(ctx, db, 1, entity.ImageTagList{{ImageID: 1, TaggedUserID: 9}}))
	sync(9)
	require.NoError(t, tags.ReplaceImageTags(ctx, db, 1, nil))
	sync()
	require.NoError(t, tags.ReplaceImageTags(ctx, db, 1, entity.ImageTagList{{ImageID: 1, TaggedUserID: 8}}))
	sync(8)
	require.NoError(t, db.Delete(&image).Error)
	sync()
}

func TestMarkPulledNotificationReadPostgres(t *testing.T) {
	ctx, u := pulledFixture(t)
	now := time.Now().Truncate(time.Microsecond)
	for _, image := range []entity.Image{
		{ID: 1, UserID: 20, URL: "older", CreatedAt: now.Add(-2 * time.Hour)},
		{ID: 2, UserID: 20, URL: "eligible", CreatedAt: now.Add(-time.Hour)},
		{ID: 3, UserID: 21, URL: "not followed", CreatedAt: now},
		{ID: 4, UserID: 20, URL: "expired", CreatedAt: now.AddDate(0, 0, -40)},
	} {
		require.NoError(t, u.DB.Create(&image).Error)
	}
	unread := func(want int64) {
		t.Helper()
		res, err := u.CountUnread(ctx)
		require.NoError(t, err)
		require.Equal(t, want, res.UnreadCount)
	}
	unread(2)
	for _, id := range []int64{-3, -4, -99} {
		err := u.MarkRead(ctx, dto.MarkNotificationReadRequest{NotificationID: id})
		require.Error(t, err)
		require.Equal(t, http.StatusNotFound, errkit.GetHTTPError(err).HTTPCode, "id %d", id)
		unread(2)
	}
	require.NoError(t, u.MarkRead(ctx, dto.MarkNotificationReadRequest{NotificationID: -1}))
	unread(1)
	require.NoError(t, u.MarkRead(ctx, dto.MarkNotificationReadRequest{NotificationID: -2}))
	unread(0)
	var moved int64
	require.NoError(t, u.DB.Model(&entity.User{}).Where("notification_pull_seen_at IS NOT NULL").Count(&moved).Error)
	require.Equal(t, int64(1), moved, "other users keep their read position")
}
