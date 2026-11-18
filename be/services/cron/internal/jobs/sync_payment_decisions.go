package jobs

import (
	"context"
	"log/slog"
	"time"
)

// DecisionSyncer is Payment's SyncBookingDecisions command: it re-sends venue
// decisions Booking has not acknowledged. Booking repeats steps safely.
type DecisionSyncer interface {
	SyncBookingDecisions(ctx context.Context, limit int32) (synced, pending int32, err error)
}

type SyncPaymentDecisions struct {
	payment DecisionSyncer
	batch   int32
	logger  *slog.Logger
}

func NewSyncPaymentDecisions(payment DecisionSyncer, batch int32, logger *slog.Logger) *SyncPaymentDecisions {
	if batch <= 0 {
		batch = 50
	}
	return &SyncPaymentDecisions{payment: payment, batch: batch, logger: logger}
}

// RunOnce sends one batch; decisions still pending wait for the next tick.
func (j *SyncPaymentDecisions) RunOnce(ctx context.Context) (int32, int32, error) {
	return j.payment.SyncBookingDecisions(ctx, j.batch)
}

// Run executes the job every interval until ctx ends.
func (j *SyncPaymentDecisions) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		synced, pending, err := j.RunOnce(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			j.logger.Warn("sync payment decisions failed; retrying next tick", "error", err)
		case synced > 0 || pending > 0:
			j.logger.Info("payment decisions synced", "synced", synced, "pending", pending)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
