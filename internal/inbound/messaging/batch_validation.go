package messaging

import (
	"context"
	"fmt"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/topic"
	"github.com/twmb/franz-go/pkg/kgo"
)

type BatchPreAckError struct {
	Err error
}

func (e *BatchPreAckError) Error() string {
	return fmt.Sprintf("batch quarantine failed before acknowledgment: %v", e.Err)
}

func (e *BatchPreAckError) Unwrap() error { return e.Err }

// QuarantineInvalidBatch removes invalid records before the transactional
// handler, then quarantines them only after valid effects commit.
func QuarantineInvalidBatch(producer Producer, _topic topic.Topic, consumerGroup string, validate func(*kgo.Record) error, next ConsumerHandlerBatch) ConsumerHandlerBatch {
	return func(ctx context.Context, records []*kgo.Record) error {
		valid := make([]*kgo.Record, 0, len(records))
		invalid := make([]*kgo.Record, 0)
		for _, record := range records {
			if err := validate(record); err != nil {
				invalid = append(invalid, record)
				continue
			}
			valid = append(valid, record)
		}
		if len(valid) > 0 {
			if err := next(ctx, valid); err != nil {
				return err
			}
		}
		for _, record := range invalid {
			if err := produceToDLQ(ctx, producer, _topic, record, consumerGroup); err != nil {
				return &BatchPreAckError{Err: err}
			}
		}
		return nil
	}
}
