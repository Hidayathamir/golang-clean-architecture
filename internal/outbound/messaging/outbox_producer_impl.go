package messaging

import (
	"context"
	"strconv"

	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/telemetry"
	"github.com/twmb/franz-go/pkg/kgo"
	"gorm.io/gorm"
)

// BuildOutboxRecord builds the Kafka record for one pending outbox row.
//
// The row's Key is the per-entity partition key set by the producer that
// inserted it; an empty Key (rows written before keys were populated) leaves
// the record key unset so franz-go assigns the partition, as before. The
// x-idempotency-key header carries the outbox row id either way, so a
// crash-republish after a successful produce is still de-duplicated by the
// consumer on the same partition.
func BuildOutboxRecord(outbox entity.Outbox) *kgo.Record {
	record := &kgo.Record{
		Topic: outbox.Topic,
		Value: outbox.Payload,
		Headers: []kgo.RecordHeader{
			{Key: "x-idempotency-key", Value: []byte(strconv.FormatInt(outbox.ID, 10))},
		},
	}
	if outbox.Key != "" {
		record.Key = []byte(outbox.Key)
	}
	return record
}

func (p *OutboxProducerImpl) ProducePending(ctx context.Context) error {
	if p.Client == nil {
		logkit.Logger.WithContext(ctx).Warn("Kafka producer is disabled, skipping outbox produce")
		return nil
	}

	return p.DB.Transaction(func(tx *gorm.DB) error {
		outboxes := entity.OutboxList{}
		err := p.OutboxRepository.FindPending(ctx, tx, &outboxes, p.Cfg.GetOutboxBatchSize())
		if err != nil {
			return errkit.AddFuncName(err, "messaging.(*OutboxProducerImpl).ProducePending")
		}

		if len(outboxes) == 0 {
			return nil
		}

		var producedIDs []int64
		for _, outbox := range outboxes {
			recordCtx := telemetry.ExtractTraceContext(ctx, outbox.TraceContext)
			record := BuildOutboxRecord(outbox)

			result := p.Client.ProduceSync(recordCtx, record)
			err = result.FirstErr()
			if err != nil {
				logkit.Logger.WithContext(ctx).WithError(err).
					WithField("outbox_id", outbox.ID).
					Error("failed to produce outbox record to Kafka")
				continue
			}

			producedIDs = append(producedIDs, outbox.ID)
		}

		if len(producedIDs) > 0 {
			err = p.OutboxRepository.MarkProduced(ctx, tx, producedIDs)
			if err != nil {
				return errkit.AddFuncName(err, "messaging.(*OutboxProducerImpl).ProducePending")
			}
		}

		logkit.Logger.WithContext(ctx).
			WithField("produced", len(producedIDs)).
			WithField("total", len(outboxes)).
			Debug("outbox produce cycle complete")

		return nil
	})
}
