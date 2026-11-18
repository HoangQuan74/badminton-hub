// Package outbox relays committed Identity integration events to the broker.
package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
)

// Store claims pending events, runs publish while they stay locked, and records
// the outcome in the same transaction. A failed publish leaves events pending.
type Store interface {
	RelayBatch(ctx context.Context, batchSize int32, publish func(context.Context, []model.OutboxMessage) error) (int, error)
}

// Publisher delivers messages at least once; consumers deduplicate.
type Publisher interface {
	Publish(ctx context.Context, messages []model.OutboxMessage) error
}

type Relay struct {
	store        Store
	publisher    Publisher
	batchSize    int32
	pollInterval time.Duration
	logger       *slog.Logger
}

func NewRelay(store Store, publisher Publisher, batchSize int32, pollInterval time.Duration, logger *slog.Logger) *Relay {
	if batchSize <= 0 {
		batchSize = 100
	}
	if pollInterval <= 0 {
		pollInterval = time.Second
	}
	return &Relay{store: store, publisher: publisher, batchSize: batchSize, pollInterval: pollInterval, logger: logger}
}

// RunOnce relays batches until the backlog is drained or an error occurs.
func (r *Relay) RunOnce(ctx context.Context) (int, error) {
	total := 0
	for {
		count, err := r.store.RelayBatch(ctx, r.batchSize, r.publisher.Publish)
		total += count
		if err != nil || count < int(r.batchSize) {
			return total, err
		}
	}
}

// Run polls until ctx is cancelled. Errors are logged and retried with backoff.
func (r *Relay) Run(ctx context.Context) {
	delay := r.pollInterval
	for {
		published, err := r.RunOnce(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			r.logger.Warn("outbox relay failed; events stay pending", "error", err, "published", published)
			delay = min(delay*2, 30*time.Second)
		default:
			if published > 0 {
				r.logger.Info("outbox events published", "count", published)
			}
			delay = r.pollInterval
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
