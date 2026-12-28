package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/notifusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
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
