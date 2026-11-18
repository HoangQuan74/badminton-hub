package identitytest

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/outbox"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
)

type fakeOutboxStore struct {
	batches []int
	err     error
	calls   int
}

func (s *fakeOutboxStore) RelayBatch(ctx context.Context, batchSize int32, publish func(context.Context, []model.OutboxMessage) error) (int, error) {
	if s.calls >= len(s.batches) {
		return 0, s.err
	}
	size := s.batches[s.calls]
	s.calls++
	if err := publish(ctx, make([]model.OutboxMessage, size)); err != nil {
		return 0, err
	}
	return size, nil
}

type fakePublisher struct {
	err       error
	published int
}

func (p *fakePublisher) Publish(_ context.Context, messages []model.OutboxMessage) error {
	if p.err != nil {
		return p.err
	}
	p.published += len(messages)
	return nil
}

func TestOutboxRelayRunOnce(t *testing.T) {
	failure := errors.New("broker down")
	tests := []struct {
		name          string
		batches       []int
		storeErr      error
		publisherErr  error
		wantPublished int
		wantCalls     int
		wantErr       error
	}{
		{name: "empty backlog", batches: []int{0}, wantCalls: 1},
		{name: "partial batch stops", batches: []int{3}, wantPublished: 3, wantCalls: 1},
		{name: "full batches drain until short batch", batches: []int{2, 2, 1}, wantPublished: 5, wantCalls: 3},
		{name: "store error after full batch", batches: []int{2}, storeErr: failure, wantPublished: 2, wantCalls: 1, wantErr: failure},
		{name: "publisher error", batches: []int{2}, publisherErr: failure, wantCalls: 1, wantErr: failure},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &fakeOutboxStore{batches: test.batches, err: test.storeErr}
			publisher := &fakePublisher{err: test.publisherErr}
			relay := outbox.NewRelay(store, publisher, 2, time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))

			published, err := relay.RunOnce(context.Background())
			if !errors.Is(err, test.wantErr) || published != test.wantPublished || store.calls != test.wantCalls || publisher.published != test.wantPublished {
				t.Fatalf("published=%d calls=%d publisherCount=%d err=%v", published, store.calls, publisher.published, err)
			}
		})
	}
}

func TestOutboxRelayRunStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	store := &fakeOutboxStore{batches: []int{0, 0, 0, 0}}
	relay := outbox.NewRelay(store, &fakePublisher{}, 0, 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := make(chan struct{})
	go func() {
		relay.Run(ctx)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("relay did not stop after cancellation")
	}
}
