package messaging_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/idempotencyusecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// transactionalFake wires an IdempotencyUsecaseMock to simulate the real
// RunDedupeTx semantics: the committed set only changes when fn succeeds, so
// a handler error or a panic rolls back and redelivery re-runs fn.
func transactionalFake(t *testing.T, committed map[string]bool) *mock.IdempotencyUsecaseMock {
	t.Helper()
	usecase := &mock.IdempotencyUsecaseMock{}
	usecase.RunDedupeTxFunc = func(_ context.Context, m idempotencyusecase.Meta, fn func(ctx context.Context) error) (bool, error) {
		if committed[m.Key] {
			return true, nil
		}
		// The reason there is no commit on error or panic is because fn must
		// return nil first.
		if err := fn(context.Background()); err != nil {
			return false, err
		}
		committed[m.Key] = true
		return false, nil
	}
	usecase.RunDedupeTxBatchFunc = func(_ context.Context, metas []idempotencyusecase.Meta, fn func(ctx context.Context, fresh []idempotencyusecase.Meta) error) error {
		fresh := make([]idempotencyusecase.Meta, 0, len(metas))
		for _, m := range metas {
			if !committed[m.Key] {
				fresh = append(fresh, m)
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		if err := fn(context.Background(), fresh); err != nil {
			return err
		}
		for _, m := range fresh {
			committed[m.Key] = true
		}
		return nil
	}
	usecase.InsertIfNotExistsFunc = func(_ context.Context, key string, _ string, _ string, _ int32, _ int64) (bool, error) {
		if committed[key] {
			return false, nil
		}
		committed[key] = true
		return true, nil
	}
	return usecase
}

func recordWithKey(key string) *kgo.Record {
	return &kgo.Record{
		Key:    []byte("k"),
		Value:  []byte("v"),
		Topic:  "user.followed",
		Offset: 5,
		Headers: []kgo.RecordHeader{
			{Key: "x-idempotency-key", Value: []byte(key)},
		},
	}
}

func recordWithoutKey() *kgo.Record {
	return &kgo.Record{Key: []byte("k"), Value: []byte("v"), Topic: "user.followed", Offset: 5}
}

func TestIdempotencyHandlerSingle_HandlerSuccessKeepsRow_AndDuplicateSkips(t *testing.T) {
	committed := map[string]bool{}
	usecase := transactionalFake(t, committed)

	runs := 0
	handler := messaging.IdempotencyHandlerSingle(usecase, "group-a", func(_ context.Context, _ *kgo.Record) error {
		runs++
		return nil
	})

	record := recordWithKey("key-2")
	require.NoError(t, handler(context.Background(), record))
	require.NoError(t, handler(context.Background(), record))
	assert.Equal(t, 1, runs)
	assert.True(t, committed["key-2"])
}

func TestIdempotencyHandlerSingle_HandlerError_RedeliveryExecutes(t *testing.T) {
	committed := map[string]bool{}
	usecase := transactionalFake(t, committed)

	failNext := true
	runs := 0
	handler := messaging.IdempotencyHandlerSingle(usecase, "group-a", func(_ context.Context, _ *kgo.Record) error {
		runs++
		if failNext {
			failNext = false
			return errors.New("handler boom")
		}
		return nil
	})

	record := recordWithKey("key-1")
	require.Error(t, handler(context.Background(), record))
	assert.False(t, committed["key-1"], "failed handler must roll back its de-dup row")

	require.NoError(t, handler(context.Background(), record))
	assert.Equal(t, 2, runs, "redelivery after handler failure must execute, not duplicate-skip")
}

func TestIdempotencyHandlerSingle_MissingKeyRunsBare(t *testing.T) {
	committed := map[string]bool{}
	usecase := transactionalFake(t, committed)
	usecase.RunDedupeTxFunc = func(_ context.Context, _ idempotencyusecase.Meta, _ func(ctx context.Context) error) (bool, error) {
		require.Fail(t, "missing key must not enter RunDedupeTx")
		return false, nil
	}

	runs := 0
	handler := messaging.IdempotencyHandlerSingle(usecase, "group-a", func(_ context.Context, _ *kgo.Record) error {
		runs++
		return nil
	})

	require.NoError(t, handler(context.Background(), recordWithoutKey()))
	assert.Equal(t, 1, runs)
}

func TestIdempotencyHandlerBatch_HandlerSuccessFiltersDuplicates(t *testing.T) {
	committed := map[string]bool{"key-6": true}
	usecase := transactionalFake(t, committed)

	var got []string
	handler := messaging.IdempotencyHandlerBatch(usecase, "group-b", func(_ context.Context, records []*kgo.Record) error {
		for _, r := range records {
			got = append(got, string(r.Headers[0].Value))
		}
		return nil
	})

	batch := []*kgo.Record{recordWithKey("key-6"), recordWithKey("key-7")}
	require.NoError(t, handler(context.Background(), batch))
	assert.Equal(t, []string{"key-7"}, got, "committed duplicate must be filtered before handler")
	assert.True(t, committed["key-7"])
}

func TestIdempotencyHandlerBatch_HandlerErrorWholeBatchRetries(t *testing.T) {
	committed := map[string]bool{}
	usecase := transactionalFake(t, committed)

	failNext := true
	runs := 0
	handler := messaging.IdempotencyHandlerBatch(usecase, "group-b", func(_ context.Context, records []*kgo.Record) error {
		runs++
		assert.Len(t, records, 2)
		if failNext {
			failNext = false
			return errors.New("batch boom")
		}
		return nil
	})

	batch := []*kgo.Record{recordWithKey("key-4"), recordWithKey("key-5")}
	require.Error(t, handler(context.Background(), batch))
	assert.Empty(t, committed, "failed batch must roll back every de-dup row")

	require.NoError(t, handler(context.Background(), batch))
	assert.Equal(t, 2, runs, "redelivery must re-run the whole batch, not duplicate-skip it")
	assert.True(t, committed["key-4"] && committed["key-5"])
}

func TestIdempotencyHandlerBatch_MissingKeyAlwaysIncluded(t *testing.T) {
	committed := map[string]bool{"key-8": true}
	usecase := transactionalFake(t, committed)

	var gotOffsets []int64
	handler := messaging.IdempotencyHandlerBatch(usecase, "group-b", func(_ context.Context, records []*kgo.Record) error {
		for _, r := range records {
			gotOffsets = append(gotOffsets, r.Offset)
		}
		return nil
	})

	keyless := recordWithoutKey()
	keyless.Offset = 9
	batch := []*kgo.Record{recordWithKey("key-8"), keyless}
	require.NoError(t, handler(context.Background(), batch))
	assert.Equal(t, []int64{9}, gotOffsets, "keyless record passes, committed keyed duplicate filters")
}

type deliveryFake struct {
	*mock.IdempotencyUsecaseMock
	committed map[string]bool
}

func (f deliveryFake) IsMarked(_ context.Context, key, _ string) (bool, error) {
	return f.committed[key], nil
}

func TestIdempotencyHandlerSinglePostInsert_HandlerErrorWritesNoRow_RedeliveryRuns(t *testing.T) {
	committed := map[string]bool{}
	usecase := idempotencyusecase.NewIdempotencyUsecaseMwLogger(deliveryFake{transactionalFake(t, committed), committed})

	failNext := true
	runs := 0
	handler := messaging.IdempotencyHandlerSinglePostInsert(usecase, "group-email", func(_ context.Context, _ *kgo.Record) error {
		runs++
		if failNext {
			failNext = false
			return errors.New("send boom")
		}
		return nil
	})

	record := recordWithKey("mail-1")
	require.Error(t, handler(context.Background(), record))
	assert.False(t, committed["mail-1"], "handler error must write no de-dup row")

	require.NoError(t, handler(context.Background(), record))
	assert.Equal(t, 2, runs, "redelivery after handler failure must execute")
	assert.True(t, committed["mail-1"], "successful handler must write the de-dup row")
}

func TestIdempotencyHandlerSinglePostInsert_SuccessThenDuplicateSkipped(t *testing.T) {
	committed := map[string]bool{}
	usecase := idempotencyusecase.NewIdempotencyUsecaseMwLogger(deliveryFake{transactionalFake(t, committed), committed})

	runs := 0
	handler := messaging.IdempotencyHandlerSinglePostInsert(usecase, "group-email", func(_ context.Context, _ *kgo.Record) error {
		runs++
		return nil
	})

	record := recordWithKey("mail-2")
	require.NoError(t, handler(context.Background(), record))
	require.NoError(t, handler(context.Background(), record))
	assert.Equal(t, 1, runs)
	assert.True(t, committed["mail-2"])
}
