package test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/cron/internal/jobs"
)

type expirerStub struct {
	batches []int32
	skipped bool
	err     error
	calls   int
}

func (e *expirerStub) ExpireHolds(context.Context, int32) (int32, bool, error) {
	if e.calls >= len(e.batches) {
		return 0, e.skipped, e.err
	}
	value := e.batches[e.calls]
	e.calls++
	return value, false, nil
}

func TestExpireHoldsRunOnce(t *testing.T) {
	failure := errors.New("booking down")
	tests := []struct {
		name      string
		stub      *expirerStub
		want      int32
		wantCalls int
		wantErr   error
	}{
		{name: "nothing overdue", stub: &expirerStub{batches: []int32{0}}, wantCalls: 1},
		{name: "drains full batches", stub: &expirerStub{batches: []int32{2, 2, 1}}, want: 5, wantCalls: 3},
		{name: "another runner holds the lock", stub: &expirerStub{skipped: true}, wantCalls: 0},
		{name: "error stops the run", stub: &expirerStub{batches: []int32{2}, err: failure}, want: 2, wantCalls: 1, wantErr: failure},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			job := jobs.NewExpireHolds(test.stub, 2, slog.New(slog.NewTextHandler(io.Discard, nil)))
			got, err := job.RunOnce(context.Background())
			if got != test.want || test.stub.calls != test.wantCalls || !errors.Is(err, test.wantErr) {
				t.Fatalf("got=%d calls=%d err=%v", got, test.stub.calls, err)
			}
		})
	}
}

func TestExpireHoldsRunStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	job := jobs.NewExpireHolds(&expirerStub{}, 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := make(chan struct{})
	go func() { job.Run(ctx, time.Hour); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("job did not stop")
	}
}

type syncerStub struct {
	calls int
	err   error
}

func (s *syncerStub) SyncBookingDecisions(_ context.Context, limit int32) (int32, int32, error) {
	s.calls++
	return limit, 0, s.err
}

func TestSyncPaymentDecisionsRunOnce(t *testing.T) {
	stub := &syncerStub{}
	job := jobs.NewSyncPaymentDecisions(stub, 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	synced, pending, err := job.RunOnce(context.Background())
	if err != nil || synced != 50 || pending != 0 || stub.calls != 1 {
		t.Fatalf("synced=%d pending=%d err=%v calls=%d", synced, pending, err, stub.calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stub.err = errors.New("payment down")
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	job.Run(ctx, 5*time.Millisecond)
	if stub.calls < 2 {
		t.Fatalf("calls=%d", stub.calls)
	}
}
