package messaging

import (
	"context"
	"fmt"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/topic"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/twmb/franz-go/pkg/kgo"
)

// BatchPreAckError requires redelivery because a handoff failed.
type BatchPreAckError struct {
	Err error
}

func (e *BatchPreAckError) Error() string {
	return fmt.Sprintf("batch quarantine failed before acknowledgment: %v", e.Err)
}

func (e *BatchPreAckError) Unwrap() error { return e.Err }

// ValidateRetry checks a single retry before it can affect a counter.
func ValidateRetry(validate func(*kgo.Record) error, next ConsumerHandlerSingle) ConsumerHandlerSingle {
	return func(ctx context.Context, record *kgo.Record) error {
		if err := validate(record); err != nil {
			return errkit.WrapNonRetryable(errkit.AddFuncName(err, "messaging.ValidateRetry"))
		}
		return next(ctx, record)
	}
}

// QuarantineInvalidBatch handles invalid records separately from valid retries.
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
			if err := callHandler(ctx, func() error { return next(ctx, valid) }); err != nil {
				// The reason valid records retry individually is because a batch failure cannot identify a bad record.
				for _, record := range valid {
					if publishErr := produceToRetry(ctx, producer, _topic, record, 1, consumerGroup); publishErr != nil {
						return errkit.AddFuncName(&BatchPreAckError{Err: publishErr}, "messaging.QuarantineInvalidBatch")
					}
				}
			}
		}
		for _, record := range invalid {
			if err := produceToDLQ(ctx, producer, _topic, record, consumerGroup); err != nil {
				return errkit.AddFuncName(&BatchPreAckError{Err: err}, "messaging.QuarantineInvalidBatch")
			}
		}
		return nil
	}
}
