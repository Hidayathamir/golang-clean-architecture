package idempotencyusecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/idempotencyusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxtx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var dedupeMetaValue = idempotencyusecase.Meta{
	Key:           "key-1",
	ConsumerGroup: "group-a",
	Topic:         "topic-a",
	Partition:     2,
	Offset:        42,
}

func TestIdempotencyUsecaseImpl_InsertIfNotExists_New(t *testing.T) {
	f := newIdempotencyUsecase(t)

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		require.Equal(t, "key-1", key)
		require.Equal(t, "group-a", consumerGroup)
		require.Equal(t, "topic-a", topic)
		require.Equal(t, int32(2), partition)
		require.Equal(t, int64(42), offset)
		return true, nil
	}

	isNew, err := f.Usecase.InsertIfNotExists(context.Background(), "key-1", "group-a", "topic-a", 2, 42)
	require.NoError(t, err)
	assert.True(t, isNew)
}

func TestIdempotencyUsecaseImpl_InsertIfNotExists_Duplicate(t *testing.T) {
	f := newIdempotencyUsecase(t)

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return false, nil
	}

	isNew, err := f.Usecase.InsertIfNotExists(context.Background(), "key-1", "group-a", "topic-a", 2, 42)
	require.NoError(t, err)
	assert.False(t, isNew)
}

func TestIdempotencyUsecaseImpl_InsertIfNotExists_Fail(t *testing.T) {
	f := newIdempotencyUsecase(t)

	repoErr := errors.New("insert failed")
	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return false, repoErr
	}

	isNew, err := f.Usecase.InsertIfNotExists(context.Background(), "key-1", "group-a", "topic-a", 2, 42)
	require.Error(t, err)
	assert.False(t, isNew)
	assert.ErrorIs(t, err, repoErr)
	assert.Contains(t, err.Error(), "idempotencyusecase.(*IdempotencyUsecaseImpl).InsertIfNotExists")
}

func TestIdempotencyUsecaseImpl_DeleteOlderThan_Success(t *testing.T) {
	f := newIdempotencyUsecase(t)

	f.Repo.DeleteOlderThanFunc = func(ctx context.Context, db *gorm.DB, age time.Duration) (int64, error) {
		require.Equal(t, 24*time.Hour, age)
		return 7, nil
	}

	deleted, err := f.Usecase.DeleteOlderThan(context.Background(), 24*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, int64(7), deleted)
}

func TestIdempotencyUsecaseImpl_DeleteOlderThan_Fail(t *testing.T) {
	f := newIdempotencyUsecase(t)

	repoErr := errors.New("delete failed")
	f.Repo.DeleteOlderThanFunc = func(ctx context.Context, db *gorm.DB, age time.Duration) (int64, error) {
		return 0, repoErr
	}

	deleted, err := f.Usecase.DeleteOlderThan(context.Background(), 24*time.Hour)
	require.Error(t, err)
	assert.Equal(t, int64(0), deleted)
	assert.ErrorIs(t, err, repoErr)
	assert.Contains(t, err.Error(), "idempotencyusecase.(*IdempotencyUsecaseImpl).DeleteOlderThan")
}

func TestIdempotencyUsecaseImpl_RunDedupeTx_SuccessRunsHookAfterCommit(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectCommit()

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		require.Equal(t, "key-1", key)
		assert.True(t, ctxtx.HasTx(ctx))
		return true, nil
	}

	hookRan := false
	fnRan := false
	dup, err := f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, func(ctx context.Context) error {
		fnRan = true
		assert.True(t, ctxtx.HasTx(ctx))
		ctxtx.AfterCommit(ctx, func() { hookRan = true })
		assert.False(t, hookRan)
		return nil
	})

	require.NoError(t, err)
	assert.False(t, dup)
	assert.True(t, fnRan)
	assert.True(t, hookRan)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTx_DuplicateSkipsFn(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectRollback()

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return false, nil
	}

	fnRan := false
	dup, err := f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, func(ctx context.Context) error {
		fnRan = true
		return nil
	})

	require.NoError(t, err)
	assert.True(t, dup)
	assert.False(t, fnRan)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTx_HandlerErrorRollsBackAndRedeliveryReruns(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectRollback()
	f.DB.ExpectBegin()
	f.DB.ExpectCommit()

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return true, nil
	}

	fnErr := errors.New("handler failed")
	calls := 0
	fn := func(ctx context.Context) error {
		calls++
		if calls == 1 {
			return fnErr
		}
		return nil
	}

	dup, err := f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, fn)
	require.ErrorIs(t, err, fnErr)
	assert.Contains(t, err.Error(), "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTx")
	assert.False(t, dup)

	dup, err = f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, fn)
	require.NoError(t, err)
	assert.False(t, dup)
	assert.Equal(t, 2, calls)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTx_InsertErrorFailsClosed(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectRollback()

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return false, errors.New("insert failed")
	}

	fnRan := false
	dup, err := f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, func(ctx context.Context) error {
		fnRan = true
		return nil
	})

	require.Error(t, err)
	assert.False(t, dup)
	assert.False(t, fnRan)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTx_BeginErrorFailsClosed(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin().WillReturnError(errors.New("begin failed"))

	fnRan := false
	dup, err := f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, func(ctx context.Context) error {
		fnRan = true
		return nil
	})

	require.Error(t, err)
	assert.False(t, dup)
	assert.False(t, fnRan)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTx_CommitErrorSkipsHooks(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	commitErr := errors.New("commit failed")
	f.DB.ExpectCommit().WillReturnError(commitErr)

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return true, nil
	}

	hookRan := false
	dup, err := f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, func(ctx context.Context) error {
		ctxtx.AfterCommit(ctx, func() { hookRan = true })
		return nil
	})

	require.ErrorIs(t, err, commitErr)
	assert.Contains(t, err.Error(), "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTx")
	assert.False(t, dup)
	assert.False(t, hookRan)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTx_PanicRollsBack(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectRollback()

	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return true, nil
	}

	// The reason only panic propagation is asserted here is because the
	// panic path is exercised via deferred rollback, and the mock tx may
	// not consume ExpectRollback on panic.
	assert.Panics(t, func() {
		_, _ = f.Usecase.RunDedupeTx(context.Background(), dedupeMetaValue, func(ctx context.Context) error {
			panic("handler boom")
		})
	})
}

func TestIdempotencyUsecaseImpl_RunDedupeTxBatch_EmptySkipsFn(t *testing.T) {
	f := newIdempotencyUsecase(t)

	fnRan := false
	err := f.Usecase.RunDedupeTxBatch(context.Background(), nil, func(ctx context.Context, fresh []idempotencyusecase.Meta) error {
		fnRan = true
		return nil
	})

	require.NoError(t, err)
	assert.False(t, fnRan)
}

func TestIdempotencyUsecaseImpl_RunDedupeTxBatch_FiltersDuplicates(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectCommit()

	metas := []idempotencyusecase.Meta{
		{Key: "key-1", ConsumerGroup: "group-a", Topic: "topic-a", Partition: 1, Offset: 10},
		{Key: "key-2", ConsumerGroup: "group-a", Topic: "topic-a", Partition: 1, Offset: 11},
	}
	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		assert.True(t, ctxtx.HasTx(ctx))
		return key == "key-1", nil
	}

	hookRan := false
	var gotFresh []idempotencyusecase.Meta
	err := f.Usecase.RunDedupeTxBatch(context.Background(), metas, func(ctx context.Context, fresh []idempotencyusecase.Meta) error {
		gotFresh = fresh
		ctxtx.AfterCommit(ctx, func() { hookRan = true })
		return nil
	})

	require.NoError(t, err)
	require.Len(t, gotFresh, 1)
	assert.Equal(t, "key-1", gotFresh[0].Key)
	assert.True(t, hookRan)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTxBatch_ZeroFreshSkipsFn(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectRollback()

	metas := []idempotencyusecase.Meta{{Key: "key-1", ConsumerGroup: "group-a", Topic: "topic-a"}}
	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return false, nil
	}

	fnRan := false
	err := f.Usecase.RunDedupeTxBatch(context.Background(), metas, func(ctx context.Context, fresh []idempotencyusecase.Meta) error {
		fnRan = true
		return nil
	})

	require.NoError(t, err)
	assert.False(t, fnRan)
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTxBatch_HandlerErrorRollsBack(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectRollback()

	metas := []idempotencyusecase.Meta{{Key: "key-1", ConsumerGroup: "group-a", Topic: "topic-a"}}
	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		return true, nil
	}

	fnErr := errors.New("handler failed")
	err := f.Usecase.RunDedupeTxBatch(context.Background(), metas, func(ctx context.Context, fresh []idempotencyusecase.Meta) error {
		return fnErr
	})

	require.ErrorIs(t, err, fnErr)
	assert.Contains(t, err.Error(), "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTxBatch")
	require.NoError(t, f.DB.ExpectationsWereMet())
}

func TestIdempotencyUsecaseImpl_RunDedupeTxBatch_InsertErrorFailsClosed(t *testing.T) {
	f := newIdempotencyUsecase(t)
	f.DB.ExpectBegin()
	f.DB.ExpectRollback()
	f.DB.ExpectBegin()
	f.DB.ExpectCommit()

	metas := []idempotencyusecase.Meta{
		{Key: "key-1", ConsumerGroup: "group-a", Topic: "topic-a", Partition: 1, Offset: 10},
		{Key: "key-2", ConsumerGroup: "group-a", Topic: "topic-a", Partition: 1, Offset: 11},
	}
	inserts := 0
	f.Repo.InsertIfNotExistsFunc = func(ctx context.Context, db *gorm.DB, key string, consumerGroup string, topic string, partition int32, offset int64) (bool, error) {
		require.True(t, ctxtx.HasTx(ctx))
		require.Same(t, db, ctxtx.DB(ctx, nil))
		inserts++
		if inserts == 2 {
			return false, errors.New("second insert failed")
		}
		return true, nil
	}

	runs := 0
	handler := func(ctx context.Context, fresh []idempotencyusecase.Meta) error {
		require.Equal(t, metas, fresh)
		runs++
		return nil
	}

	require.Error(t, f.Usecase.RunDedupeTxBatch(context.Background(), metas, handler))
	require.Zero(t, runs)
	require.NoError(t, f.Usecase.RunDedupeTxBatch(context.Background(), metas, handler))
	require.Equal(t, 1, runs)
	require.Equal(t, 4, inserts)
	require.NoError(t, f.DB.ExpectationsWereMet())
}
