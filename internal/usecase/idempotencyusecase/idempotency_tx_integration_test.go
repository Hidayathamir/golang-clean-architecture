package idempotencyusecase_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/idempotencyusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxtx"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func itoa(i int) string { return strconv.Itoa(i) }

// TestRunDedupeTx_RealPostgresRollbackInvisibility proves crash atomicity
// against real Postgres: a handler that writes then fails (or panics)
// leaves NEITHER the de-dup row NOR the handler row visible, so redelivery
// re-runs. Success commits both; duplicate skips fn.
// Requires the disposable test runner and PROBE_PG=1.
func TestRunDedupeTx_RealPostgresRollbackInvisibility(t *testing.T) {
	cfg := config.DisposableTestConfig(true)
	if cfg == nil {
		t.Skip("requires a disposable PostgreSQL test project")
	}
	dsn := "host=" + cfg.GetDatabaseHost() + " port=" + itoa(cfg.GetDatabasePort()) +
		" user=" + cfg.GetDatabaseUsername() + " password=" + cfg.GetDatabasePassword() +
		" dbname=" + cfg.GetDatabaseName() + " sslmode=disable"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	var name string
	require.NoError(t, db.Raw("SELECT current_database()").Row().Scan(&name))
	require.Equal(t, cfg.GetDatabaseName(), name)

	repo := repository.NewIdempotencyRepository(cfg)
	u := idempotencyusecase.NewIdempotencyUsecase(cfg, db, repo)

	writeNotif := func(userID int64) func(context.Context) error {
		return func(ctx context.Context) error {
			n := entity.Notification{UserID: userID, ActorID: 999001, Type: entity.NotificationTypeLike, ImageID: 999001}
			return ctxtx.DB(ctx, db).WithContext(ctx).Create(&n).Error
		}
	}
	countNotifs := func(userID int64) int64 {
		var c int64
		require.NoError(t, db.Model(&entity.Notification{}).Where("user_id = ?", userID).Count(&c).Error)
		return c
	}
	cleanup := func(key string, userID int64) {
		db.Delete(&entity.MessageIdempotency{}, "idempotency_key = ?", key)
		db.Delete(&entity.Notification{}, "user_id = ?", userID)
	}

	ctx := context.Background()
	meta := idempotencyusecase.Meta{Key: "probe-tx-rollback-key", ConsumerGroup: "probe", Topic: "probe", Partition: 0, Offset: 1}

	// The reason case 1 writes then fails is because neither row must be
	// visible afterwards, and redelivery must re-run.
	cleanup(meta.Key, 999001)
	runs := 0
	failFn := func(ctx context.Context) error {
		runs++
		require.NoError(t, writeNotif(999001)(ctx))
		return errors.New("simulated crash mid-handler")
	}
	_, err = u.RunDedupeTx(ctx, meta, failFn)
	require.Error(t, err)
	require.EqualValues(t, 0, countNotifs(999001), "rolled-back handler write must be invisible")
	var n int64
	require.NoError(t, db.Model(&entity.MessageIdempotency{}).Where("idempotency_key = ?", meta.Key).Count(&n).Error)
	require.EqualValues(t, 0, n, "rolled-back de-dup row must be invisible")

	dup, err := u.RunDedupeTx(ctx, meta, func(ctx context.Context) error {
		runs++
		return writeNotif(999001)(ctx)
	})
	require.NoError(t, err)
	require.False(t, dup)
	require.Equal(t, 2, runs, "redelivery after rollback must execute fn")
	require.EqualValues(t, 1, countNotifs(999001))

	// The reason case 2 submits a duplicate after success is because fn
	// must not run again and no second row must appear.
	dup, err = u.RunDedupeTx(ctx, meta, failFn)
	require.NoError(t, err)
	require.True(t, dup)
	require.Equal(t, 2, runs, "duplicate must skip fn")
	require.EqualValues(t, 1, countNotifs(999001))
	cleanup(meta.Key, 999001)

	// The reason case 3 panics inside fn is because the tx must roll back
	// (defer) and rows must stay invisible.
	meta2 := meta
	meta2.Key = "probe-tx-panic-key"
	require.Panics(t, func() {
		_, _ = u.RunDedupeTx(ctx, meta2, func(ctx context.Context) error {
			require.NoError(t, writeNotif(999002)(ctx))
			panic("simulated process crash")
		})
	})
	require.EqualValues(t, 0, countNotifs(999002), "panic must roll back handler write")
	require.NoError(t, db.Model(&entity.MessageIdempotency{}).Where("idempotency_key = ?", meta2.Key).Count(&n).Error)
	require.EqualValues(t, 0, n, "panic must roll back de-dup row")
	cleanup(meta2.Key, 999002)
}
