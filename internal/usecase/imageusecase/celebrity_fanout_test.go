package imageusecase_test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/imageusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxtx"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// celebrityStatRepo returns a stat repo reporting followerCount for author 42.
func celebrityStatRepo(count int) *mock.UserStatRepositoryMock {
	return &mock.UserStatRepositoryMock{
		FindByUserIDFunc: func(ctx context.Context, db *gorm.DB, userStat *entity.UserStat, userID int64) error {
			// The reason only follower count is set here is because this fake is
			// the follower count source only; the author is asserted by callers.
			*userStat = entity.UserStat{UserID: userID, FollowerCount: count}
			return nil
		},
	}
}

func TestImageUsecaseImpl_NotifyFollowerOnUpload_CelebritySkipsFanOut(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	followRepository := &mock.FollowRepositoryMock{}
	notifUsecase := &mock.NotifUsecaseMock{}
	u := &imageusecase.ImageUsecaseImpl{
		Cfg:                config.NewConfig(),
		DB:                 gormDB,
		UserStatRepository: celebrityStatRepo(20000),
		FollowRepository:   followRepository,
		NotifUsecase:       notifUsecase,
	}
	err := u.NotifyFollowerOnUpload(context.Background(), dto.NotifyFollowerOnUploadRequest{UserID: 42, ImageID: 77, URL: "http://x/77.jpg"})
	require.NoError(t, err)
	require.Empty(t, followRepository.FindByFollowingIDCalls(), "celebrity post must not load followers")
	require.Empty(t, notifUsecase.NotifyCalls(), "celebrity post must create zero notification rows")
}

func TestImageUsecaseImpl_NotifyFollowerOnUpload_NormalAuthorFansOutWithImageID(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	followRepository := &mock.FollowRepositoryMock{}
	followRepository.FindByFollowingIDFunc = func(ctx context.Context, db *gorm.DB, followList *entity.FollowList, followingID int64) error {
		require.Equal(t, int64(42), followingID)
		*followList = entity.FollowList{{FollowerID: 7, FollowingID: 42}}
		return nil
	}
	var got dto.NotifyRequest
	notifUsecase := &mock.NotifUsecaseMock{
		NotifyFunc: func(ctx context.Context, req dto.NotifyRequest) error {
			got = req
			return nil
		},
	}
	u := &imageusecase.ImageUsecaseImpl{
		Cfg:                config.NewConfig(),
		DB:                 gormDB,
		UserStatRepository: celebrityStatRepo(5),
		FollowRepository:   followRepository,
		NotifUsecase:       notifUsecase,
	}
	err := u.NotifyFollowerOnUpload(context.Background(), dto.NotifyFollowerOnUploadRequest{UserID: 42, ImageID: 77, URL: "http://x/77.jpg"})
	require.NoError(t, err)
	require.Equal(t, int64(7), got.UserID)
	require.Equal(t, int64(42), got.ActorID)
	require.Equal(t, int64(77), got.ImageID)
	require.Equal(t, entity.NotificationTypeNewPost, got.Type)
}

func TestImageUsecaseImpl_NotifyFollowerOnUpload_OneFollowerFailureDoesNotAbort(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	followRepository := &mock.FollowRepositoryMock{}
	followRepository.FindByFollowingIDFunc = func(ctx context.Context, db *gorm.DB, followList *entity.FollowList, followingID int64) error {
		*followList = entity.FollowList{
			{FollowerID: 7, FollowingID: 42},
			{FollowerID: 8, FollowingID: 42},
			{FollowerID: 9, FollowingID: 42},
		}
		return nil
	}
	var attempted []int64
	notifUsecase := &mock.NotifUsecaseMock{
		NotifyFunc: func(ctx context.Context, req dto.NotifyRequest) error {
			attempted = append(attempted, req.UserID)
			if req.UserID == 8 {
				return errors.New("boom")
			}
			return nil
		},
	}
	producer := &mock.ImageProducerMock{SendImageUploadedFunc: func(context.Context, *gorm.DB, *dto.ImageUploadedEvent) error { return nil }}
	u := &imageusecase.ImageUsecaseImpl{
		Cfg:                config.NewConfig(),
		DB:                 gormDB,
		UserStatRepository: celebrityStatRepo(5),
		FollowRepository:   followRepository,
		NotifUsecase:       notifUsecase,
		ImageProducer:      producer,
	}
	err := u.NotifyFollowerOnUpload(context.Background(), dto.NotifyFollowerOnUploadRequest{UserID: 42, ImageID: 77, URL: "http://x/77.jpg"})
	require.NoError(t, err, "one follower failure must not abort the fan-out")
	require.Equal(t, []int64{7, 8, 9}, attempted)
	require.Len(t, producer.SendImageUploadedCalls(), 1)
	require.Equal(t, &dto.ImageUploadedEvent{ID: 77, UserID: 42, URL: "http://x/77.jpg", RecipientID: 8}, producer.SendImageUploadedCalls()[0].Event)
}

// TestImageUsecaseImpl_NotifyFollowerOnUpload_TxPoisonFollowerRollsBackToSavepoint
// proves in-tx fan-out: a follower Notify error rolls back to its
// savepoint and truncates that follower's after-commit hooks, while
// survivors still notify.
func TestImageUsecaseImpl_NotifyFollowerOnUpload_TxPoisonFollowerRollsBackToSavepoint(t *testing.T) {
	gormDB, sqlMock := newFakeDB(t)
	followRepository := &mock.FollowRepositoryMock{}
	followRepository.FindByFollowingIDFunc = func(ctx context.Context, db *gorm.DB, followList *entity.FollowList, followingID int64) error {
		require.NotSame(t, gormDB, db, "must read via the tx from ctx, not the fallback")
		*followList = entity.FollowList{
			{FollowerID: 7, FollowingID: 42},
			{FollowerID: 8, FollowingID: 42},
			{FollowerID: 9, FollowingID: 42},
		}
		return nil
	}
	var attempted []int64
	notifUsecase := &mock.NotifUsecaseMock{
		NotifyFunc: func(ctx context.Context, req dto.NotifyRequest) error {
			attempted = append(attempted, req.UserID)
			// The reason a post-commit publish hook is registered per follower is
			// because the fake mimics notifusecase, including for the poisoned
			// follower.
			ctxtx.AfterCommit(ctx, func() {})
			if req.UserID == 8 {
				return errors.New("boom")
			}
			return nil
		},
	}
	producer := &mock.ImageProducerMock{SendImageUploadedFunc: func(context.Context, *gorm.DB, *dto.ImageUploadedEvent) error { return nil }}
	u := &imageusecase.ImageUsecaseImpl{
		Cfg:                config.NewConfig(),
		DB:                 gormDB,
		UserStatRepository: celebrityStatRepo(5),
		FollowRepository:   followRepository,
		NotifUsecase:       notifUsecase,
		ImageProducer:      producer,
	}

	sqlMock.ExpectBegin()
	sqlMock.ExpectExec(regexp.QuoteMeta("SAVEPOINT notify_follower")).WillReturnResult(sqlmock.NewResult(0, 1))
	sqlMock.ExpectExec(regexp.QuoteMeta("SAVEPOINT notify_follower")).WillReturnResult(sqlmock.NewResult(0, 1))
	sqlMock.ExpectExec(regexp.QuoteMeta("ROLLBACK TO SAVEPOINT notify_follower")).WillReturnResult(sqlmock.NewResult(0, 1))
	sqlMock.ExpectExec(regexp.QuoteMeta("SAVEPOINT notify_follower")).WillReturnResult(sqlmock.NewResult(0, 1))
	sqlMock.ExpectCommit()

	tx := gormDB.Begin()
	require.NoError(t, tx.Error)
	ctx := ctxtx.WithTx(context.Background(), tx)
	err := u.NotifyFollowerOnUpload(ctx, dto.NotifyFollowerOnUploadRequest{UserID: 42, ImageID: 77, URL: "http://x/77.jpg"})
	require.NoError(t, err, "poison follower must not abort the in-tx fan-out")
	require.Equal(t, []int64{7, 8, 9}, attempted)
	require.Len(t, producer.SendImageUploadedCalls(), 1)
	require.Equal(t, &dto.ImageUploadedEvent{ID: 77, UserID: 42, URL: "http://x/77.jpg", RecipientID: 8}, producer.SendImageUploadedCalls()[0].Event)
	require.Equal(t, 2, ctxtx.HookCount(ctx), "poison follower hook truncated, survivors kept")
	require.NoError(t, tx.Commit().Error)
	require.NoError(t, sqlMock.ExpectationsWereMet())
}
