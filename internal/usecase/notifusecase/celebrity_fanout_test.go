package notifusecase_test

import (
	"context"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/notifusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var celebBase = time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

// newCelebNotif builds a NotifUsecaseImpl with pull-path mocks. rows and
// images are returned verbatim (already keyset-filtered by the fake repo).
func newCelebNotif(t *testing.T, watermark *time.Time, rows entity.NotificationList, images entity.ImageList) (*notifusecase.NotifUsecaseImpl, *mock.UserRepositoryMock, *mock.ImageRepositoryMock, *mock.NotificationRepositoryMock) {
	t.Helper()
	gormDB, _ := newFakeDB(t)
	cfg := config.NewConfig()
	cfg.Set(config.NotificationsCelebrityFollowerThreshold, 10000)
	cfg.Set(config.NotificationsCelebrityRecentDays, 30)
	notificationRepository := &mock.NotificationRepositoryMock{}
	userRepository := &mock.UserRepositoryMock{}
	imageRepository := &mock.ImageRepositoryMock{}
	notificationRepository.FindByUserIDFunc = func(ctx context.Context, db *gorm.DB, list *entity.NotificationList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
		*list = rows
		return nil
	}
	imageRepository.FindCelebrityPostsForFollowerFunc = func(ctx context.Context, db *gorm.DB, list *entity.ImageList, followerID int64, threshold int64, since time.Time, cursorCreatedAt time.Time, cursorID int64, limit int) error {
		*list = images
		return nil
	}
	userRepository.FindByIDFunc = func(ctx context.Context, db *gorm.DB, user *entity.User, id int64) error {
		*user = entity.User{ID: id, NotificationPullSeenAt: watermark}
		return nil
	}
	userRepository.FindByIDsFunc = func(ctx context.Context, db *gorm.DB, userList *entity.UserList, ids []int64) error {
		*userList = entity.UserList{{ID: 4, Name: "Alice"}, {ID: 99, Name: "Celeb"}}
		return nil
	}
	u := &notifusecase.NotifUsecaseImpl{
		Config:                 cfg,
		DB:                     gormDB,
		NotificationRepository: notificationRepository,
		UserRepository:         userRepository,
		ImageRepository:        imageRepository,
	}
	return u, userRepository, imageRepository, notificationRepository
}

func TestNotifUsecaseImpl_List_IncludesCelebrityPullMergedSorted(t *testing.T) {
	// The reason the watermark is 90 minutes after the base is because
	// it sits between pull images 8 and 9.
	seenAt := celebBase.Add(90 * time.Minute)
	u, _, _, _ := newCelebNotif(t, &seenAt,
		entity.NotificationList{{ID: 50, UserID: 7, ActorID: 4, Type: entity.NotificationTypeLike, ImageID: 10, CreatedAt: celebBase.Add(2 * time.Hour)}},
		entity.ImageList{
			{ID: 9, UserID: 99, CreatedAt: celebBase.Add(3 * time.Hour)},
			{ID: 8, UserID: 99, CreatedAt: celebBase.Add(1 * time.Hour)},
		})
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	res, err := u.List(ctx, dto.NotificationsRequest{Page: dto.PageRequest{Limit: 20}})
	require.NoError(t, err)
	require.Len(t, res.Data, 3)
	require.Equal(t, int64(-9), res.Data[0].ID)
	require.False(t, res.Data[0].IsRead)
	require.Equal(t, entity.NotificationTypeNewPost, res.Data[0].Type)
	require.Equal(t, int64(9), res.Data[0].ImageID)
	require.Equal(t, "Celeb", res.Data[0].ActorName)
	require.Equal(t, int64(50), res.Data[1].ID)
	require.Equal(t, int64(-8), res.Data[2].ID)
	require.True(t, res.Data[2].IsRead, "post at/before watermark is seen, not new")
}

func TestNotifUsecaseImpl_List_PaginationAcrossSources(t *testing.T) {
	u, _, _, _ := newCelebNotif(t, nil,
		entity.NotificationList{{ID: 50, UserID: 7, ActorID: 4, Type: entity.NotificationTypeLike, ImageID: 10, CreatedAt: celebBase.Add(2 * time.Hour)}},
		entity.ImageList{
			{ID: 9, UserID: 99, CreatedAt: celebBase.Add(3 * time.Hour)},
			{ID: 8, UserID: 99, CreatedAt: celebBase.Add(1 * time.Hour)},
		})
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	page1, err := u.List(ctx, dto.NotificationsRequest{Page: dto.PageRequest{Limit: 2}})
	require.NoError(t, err)
	require.Len(t, page1.Data, 2)
	require.Equal(t, int64(-9), page1.Data[0].ID)
	require.Equal(t, int64(50), page1.Data[1].ID)
	require.NotEmpty(t, page1.NextCursor)
	cursor, hasCursor, err := dto.PageRequest{Cursor: page1.NextCursor}.DecodeCursor()
	require.NoError(t, err)
	require.True(t, hasCursor)
	require.Equal(t, int64(50), cursor.ID, "page 1 ends on a row, cursor stays positive")

	// The reason page 2 is asserted this way is because the row repo
	// returns nothing new and the pull repo returns the older post.
	u2, _, _, _ := newCelebNotif(t, nil, entity.NotificationList{},
		entity.ImageList{{ID: 8, UserID: 99, CreatedAt: celebBase.Add(1 * time.Hour)}})
	page2, err := u2.List(ctx, dto.NotificationsRequest{Page: dto.PageRequest{Limit: 2, Cursor: page1.NextCursor}})
	require.NoError(t, err)
	require.Len(t, page2.Data, 1)
	require.Equal(t, int64(-8), page2.Data[0].ID)
}

func TestNotifUsecaseImpl_List_NormalOnlyRegression(t *testing.T) {
	u, _, _, _ := newCelebNotif(t, nil,
		entity.NotificationList{{ID: 1, UserID: 7, ActorID: 4, Type: entity.NotificationTypeFollow, CreatedAt: celebBase}},
		entity.ImageList{})
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	res, err := u.List(ctx, dto.NotificationsRequest{Page: dto.PageRequest{Limit: 20}})
	require.NoError(t, err)
	require.Len(t, res.Data, 1)
	require.Equal(t, int64(1), res.Data[0].ID)
	require.Empty(t, res.NextCursor)
}

func TestNotifUsecaseImpl_MarkRead_SyntheticAdvancesWatermark(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	notificationRepository := &mock.NotificationRepositoryMock{}
	userRepository := &mock.UserRepositoryMock{}
	imageRepository := &mock.ImageRepositoryMock{}
	imgAt := celebBase.Add(time.Hour)
	imageRepository.FindCelebrityPostForFollowerFunc = func(_ context.Context, _ *gorm.DB, image *entity.Image, followerID int64, _ int64, _ time.Time, id int64) error {
		require.Equal(t, int64(7), followerID)
		require.Equal(t, int64(9), id)
		*image = entity.Image{ID: 9, UserID: 99, CreatedAt: imgAt}
		return nil
	}
	var gotAt time.Time
	var gotUser int64
	userRepository.SetNotificationPullSeenAtByIDFunc = func(ctx context.Context, db *gorm.DB, userID int64, at time.Time) error {
		gotUser = userID
		gotAt = at
		return nil
	}
	u := &notifusecase.NotifUsecaseImpl{
		DB:                     gormDB,
		NotificationRepository: notificationRepository,
		UserRepository:         userRepository,
		ImageRepository:        imageRepository,
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	err := u.MarkRead(ctx, dto.MarkNotificationReadRequest{NotificationID: -9})
	require.NoError(t, err)
	require.Equal(t, int64(7), gotUser)
	require.Equal(t, imgAt, gotAt)
	require.Empty(t, notificationRepository.MarkReadByIDCalls(), "synthetic id must not hit the row path")
}

func TestNotifUsecaseImpl_MarkAllRead_AdvancesPullWatermark(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	notificationRepository := &mock.NotificationRepositoryMock{}
	userRepository := &mock.UserRepositoryMock{}
	notificationRepository.MarkAllReadByUserIDFunc = func(ctx context.Context, db *gorm.DB, userID int64) (int64, error) {
		return 2, nil
	}
	var gotUser int64
	userRepository.SetNotificationPullSeenAtByIDFunc = func(ctx context.Context, db *gorm.DB, userID int64, at time.Time) error {
		gotUser = userID
		require.False(t, at.IsZero())
		return nil
	}
	u := &notifusecase.NotifUsecaseImpl{
		DB:                     gormDB,
		NotificationRepository: notificationRepository,
		UserRepository:         userRepository,
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	err := u.MarkAllRead(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(7), gotUser)
}

func TestNotifUsecaseImpl_CountUnread_IncludesUnseenCelebrityPosts(t *testing.T) {
	u, _, imageRepository, notificationRepository := newCelebNotif(t, nil, nil, nil)
	notificationRepository.CountUnreadByUserIDFunc = func(ctx context.Context, db *gorm.DB, userID int64) (int64, error) {
		return 2, nil
	}
	imageRepository.CountUnseenCelebrityPostsForFollowerFunc = func(ctx context.Context, db *gorm.DB, followerID int64, threshold int64, since time.Time) (int64, error) {
		return 3, nil
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	res, err := u.CountUnread(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(5), res.UnreadCount)
}
