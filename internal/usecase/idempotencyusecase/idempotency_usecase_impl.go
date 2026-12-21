package idempotencyusecase

import (
	"context"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxtx"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/sirupsen/logrus"
)

func (u *IdempotencyUsecaseImpl) DeleteOlderThan(ctx context.Context, age time.Duration) (int64, error) {
	deleted, err := u.IdempotencyRepository.DeleteOlderThan(ctx, u.DB, age)
	if err != nil {
		return 0, errkit.AddFuncName(err, "idempotencyusecase.(*IdempotencyUsecaseImpl).DeleteOlderThan")
	}
	return deleted, nil
}

func (u *IdempotencyUsecaseImpl) InsertIfNotExists(ctx context.Context, key, consumerGroup, topic string, partition int32, offset int64) (bool, error) {
	isNew, err := u.IdempotencyRepository.InsertIfNotExists(ctx, u.DB, key, consumerGroup, topic, partition, offset)
	if err != nil {
		return false, errkit.AddFuncName(err, "idempotencyusecase.(*IdempotencyUsecaseImpl).InsertIfNotExists")
	}
	return isNew, nil
}

// RunDedupeTx inserts the de-dup row and runs fn inside one transaction, so a
// crash or handler error rolls both back together and redelivery re-runs fn.
// Begin/insert infra errors fail open: fn runs on the bare ctx and its error
// is returned. Hooks registered via ctxtx.AfterCommit run after commit.
func (u *IdempotencyUsecaseImpl) RunDedupeTx(ctx context.Context, m Meta, fn func(ctx context.Context) error) (bool, error) {
	tx := u.DB.Begin()
	if tx.Error != nil {
		logkit.Logger.WithContext(ctx).WithError(tx.Error).WithFields(m.logFields()).Error("idempotency tx begin failed, processing without tx")
		if fnErr := fn(ctx); fnErr != nil {
			return false, errkit.AddFuncName(fnErr, "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTx")
		}
		return false, nil
	}

	finished := false
	defer func() {
		if !finished {
			_ = tx.Rollback().Error
		}
	}()

	txCtx := ctxtx.WithTx(ctx, tx)
	isNew, err := u.IdempotencyRepository.InsertIfNotExists(txCtx, tx, m.Key, m.ConsumerGroup, m.Topic, m.Partition, m.Offset)
	if err != nil {
		logkit.Logger.WithContext(ctx).WithError(err).WithFields(m.logFields()).Error("idempotency insert failed, processing without tx")
		_ = tx.Rollback().Error
		finished = true
		if fnErr := fn(ctx); fnErr != nil {
			return false, errkit.AddFuncName(fnErr, "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTx")
		}
		return false, nil
	}

	if !isNew {
		return true, nil
	}

	if fnErr := fn(txCtx); fnErr != nil {
		return false, errkit.AddFuncName(fnErr, "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTx")
	}

	if err := tx.Commit().Error; err != nil {
		logkit.Logger.WithContext(ctx).WithError(err).WithFields(m.logFields()).Error("idempotency tx commit outcome unknown")
		return false, errkit.AddFuncName(err, "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTx")
	}
	finished = true

	ctxtx.RunAfterCommitHooks(txCtx)
	return false, nil
}

// RunDedupeTxBatch inserts every de-dup row in one transaction and runs fn
// once with only the fresh metas. Zero fresh rolls back and skips fn. An
// insert infra error rolls back and falls back to per-record autocommit
// de-dup, running fn on the bare ctx.
func (u *IdempotencyUsecaseImpl) RunDedupeTxBatch(ctx context.Context, metas []Meta, fn func(ctx context.Context, fresh []Meta) error) error {
	if len(metas) == 0 {
		return nil
	}

	tx := u.DB.Begin()
	if tx.Error != nil {
		logkit.Logger.WithContext(ctx).WithError(tx.Error).WithFields(logrus.Fields{"count": len(metas)}).Error("idempotency tx begin failed, processing without tx")
		return u.runDedupeBatchBare(ctx, metas, fn)
	}

	finished := false
	defer func() {
		if !finished {
			_ = tx.Rollback().Error
		}
	}()

	txCtx := ctxtx.WithTx(ctx, tx)
	fresh := make([]Meta, 0, len(metas))
	for _, m := range metas {
		isNew, err := u.IdempotencyRepository.InsertIfNotExists(txCtx, tx, m.Key, m.ConsumerGroup, m.Topic, m.Partition, m.Offset)
		if err != nil {
			logkit.Logger.WithContext(ctx).WithError(err).WithFields(m.logFields()).Error("idempotency insert failed, processing without tx")
			_ = tx.Rollback().Error
			finished = true
			return u.runDedupeBatchBare(ctx, metas, fn)
		}
		if isNew {
			fresh = append(fresh, m)
		}
	}

	if len(fresh) == 0 {
		return nil
	}

	if fnErr := fn(txCtx, fresh); fnErr != nil {
		return errkit.AddFuncName(fnErr, "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTxBatch")
	}

	if err := tx.Commit().Error; err != nil {
		logkit.Logger.WithContext(ctx).WithError(err).WithFields(logrus.Fields{"count": len(metas)}).Error("idempotency tx commit outcome unknown")
		return errkit.AddFuncName(err, "idempotencyusecase.(*IdempotencyUsecaseImpl).RunDedupeTxBatch")
	}
	finished = true

	ctxtx.RunAfterCommitHooks(txCtx)
	return nil
}

// runDedupeBatchBare is the fail-open batch path: per-record autocommit
// de-dup on u.DB, then fn on the bare ctx with the fresh metas.
func (u *IdempotencyUsecaseImpl) runDedupeBatchBare(ctx context.Context, metas []Meta, fn func(ctx context.Context, fresh []Meta) error) error {
	fresh := make([]Meta, 0, len(metas))
	for _, m := range metas {
		isNew, err := u.InsertIfNotExists(ctx, m.Key, m.ConsumerGroup, m.Topic, m.Partition, m.Offset)
		if err != nil {
			logkit.Logger.WithContext(ctx).WithError(err).WithFields(m.logFields()).Error("idempotency check failed, including record without idempotency")
			fresh = append(fresh, m)
			continue
		}
		if isNew {
			fresh = append(fresh, m)
		}
	}

	if len(fresh) == 0 {
		return nil
	}

	if fnErr := fn(ctx, fresh); fnErr != nil {
		return errkit.AddFuncName(fnErr, "idempotencyusecase.(*IdempotencyUsecaseImpl).runDedupeBatchBare")
	}
	return nil
}

// logFields returns the identifying fields of one de-dup record for logs.
func (m Meta) logFields() logrus.Fields {
	return logrus.Fields{
		"idempotency_key": m.Key,
		"consumer_group":  m.ConsumerGroup,
		"topic":           m.Topic,
		"partition":       m.Partition,
		"record_offset":   m.Offset,
	}
}
