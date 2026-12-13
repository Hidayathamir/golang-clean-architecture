package messaging_test

import (
	"context"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/idempotencyusecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// TestIdempotencyCrashAfterDedupeInsert_RedeliveryMustExecute simulates a
// process crash (panic, as callHandler would convert) mid-handler inside the
// de-dup transaction. The fake only commits after fn returns nil, so the
// panic rolls back: redelivery must execute the handler, not duplicate-skip.
func TestIdempotencyCrashAfterDedupeInsert_RedeliveryMustExecute(t *testing.T) {
	committed := map[string]bool{}
	usecase := transactionalFake(t, committed)
	// The reason the transactional fake shape is restated here is because
	// the crash path needs RunDedupeTx to propagate the panic without
	// committing, and the restated shape keeps the crash semantics local
	// to this test.
	usecase.RunDedupeTxFunc = func(_ context.Context, m idempotencyusecase.Meta, fn func(ctx context.Context) error) (bool, error) {
		if committed[m.Key] {
			return true, nil
		}
		if err := fn(context.Background()); err != nil {
			return false, err
		}
		committed[m.Key] = true
		return false, nil
	}

	runs := 0
	crashed := false
	handler := messaging.IdempotencyHandlerSingle(usecase, "group-crash", func(_ context.Context, _ *kgo.Record) error {
		runs++
		if !crashed {
			crashed = true
			panic("simulated process crash mid-handler")
		}
		return nil
	})

	record := recordWithKey("crash-key-1")
	require.Panics(t, func() {
		_ = handler(context.Background(), record)
	})
	assert.False(t, committed["crash-key-1"], "panic must not commit the de-dup row")

	require.NoError(t, handler(context.Background(), record))
	assert.Equal(t, 2, runs, "redelivery after crash must execute handler, not duplicate-skip (message lost)")
}
