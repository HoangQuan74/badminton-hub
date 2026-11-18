package identitytest

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	outboxPostgres "github.com/kainguyen/badminton-hub/be/services/identity/internal/repository/postgres/outbox"
)

type venueEvent struct {
	EventID       string `json:"event_id"`
	EventType     string `json:"event_type"`
	AggregateID   string `json:"aggregate_id"`
	CorrelationID string `json:"correlation_id"`
	Payload       struct {
		VenueID        string `json:"venue_id"`
		OrganizationID string `json:"organization_id"`
		Timezone       string `json:"timezone"`
		Status         string `json:"status"`
		Version        int64  `json:"version"`
	} `json:"payload"`
}

func outboxTestVenue(t *testing.T, pool *pgxpool.Pool) (organizationID, venueID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	organizationID, venueID = uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO identity.organizations (id, name, slug, status) VALUES ($1, 'Outbox test', $2, 'ACTIVE')`, organizationID, "outbox-"+organizationID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.venues (id, organization_id, name, slug, timezone, status) VALUES ($1, $2, 'Outbox venue', $3, 'Asia/Ho_Chi_Minh', 'DRAFT')`, venueID, organizationID, "outbox-"+venueID.String()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM identity.outbox_events WHERE aggregate_id = $1`, venueID)
		_, _ = pool.Exec(ctx, `ALTER TABLE identity.venues DISABLE TRIGGER venues_enqueue_upserted`)
		_, _ = pool.Exec(ctx, `DELETE FROM identity.venues WHERE id = $1`, venueID)
		_, _ = pool.Exec(ctx, `ALTER TABLE identity.venues ENABLE TRIGGER venues_enqueue_upserted`)
		_, _ = pool.Exec(ctx, `DELETE FROM identity.organizations WHERE id = $1`, organizationID)
	})
	return organizationID, venueID
}

func venueEvents(t *testing.T, pool *pgxpool.Pool, venueID uuid.UUID) []venueEvent {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT payload FROM identity.outbox_events WHERE aggregate_id = $1 ORDER BY occurred_at, (payload->'payload'->>'version')::bigint`, venueID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var events []venueEvent
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var event venueEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	return events
}

func TestVenueWritesEnqueueVersionedEvents(t *testing.T) {
	pool := staffTestPool(t)
	ctx := context.Background()
	organizationID, venueID := outboxTestVenue(t, pool)

	if _, err := pool.Exec(ctx, `UPDATE identity.venues SET timezone = 'Asia/Bangkok' WHERE id = $1`, venueID); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.correlation_id', 'request-42', true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.venues SET status = 'ARCHIVED' WHERE id = $1`, venueID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	// A rolled-back write must not leave an event behind.
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE identity.venues SET timezone = 'UTC' WHERE id = $1`, venueID); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)

	events := venueEvents(t, pool, venueID)
	if len(events) != 3 {
		t.Fatalf("events=%d", len(events))
	}
	want := []struct {
		timezone, status string
		version          int64
	}{{"Asia/Ho_Chi_Minh", "DRAFT", 1}, {"Asia/Bangkok", "DRAFT", 2}, {"Asia/Bangkok", "ARCHIVED", 3}}
	for index, event := range events {
		if event.EventType != "identity.venue.upserted.v1" || event.AggregateID != venueID.String() || event.Payload.VenueID != venueID.String() || event.Payload.OrganizationID != organizationID.String() {
			t.Fatalf("event %d envelope=%+v", index, event)
		}
		if event.Payload.Timezone != want[index].timezone || event.Payload.Status != want[index].status || event.Payload.Version != want[index].version {
			t.Fatalf("event %d payload=%+v", index, event.Payload)
		}
	}
	if events[2].CorrelationID != "request-42" || events[0].CorrelationID != events[0].EventID {
		t.Fatalf("correlation ids: %q %q", events[0].CorrelationID, events[2].CorrelationID)
	}
}

type capturingPublisher struct {
	mu       sync.Mutex
	err      error
	delay    time.Duration
	messages []model.OutboxMessage
}

func (p *capturingPublisher) Publish(_ context.Context, messages []model.OutboxMessage) error {
	time.Sleep(p.delay)
	if p.err != nil {
		return p.err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages = append(p.messages, messages...)
	return nil
}

func TestOutboxRelayBatchPublishesOnceAndRetriesFailures(t *testing.T) {
	pool := staffTestPool(t)
	ctx := context.Background()
	_, venueID := outboxTestVenue(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE identity.venues SET name = 'Renamed' WHERE id = $1`, venueID); err != nil {
		t.Fatal(err)
	}
	repository := outboxPostgres.NewRepository(pool)

	failing := &capturingPublisher{err: errors.New("broker down")}
	if _, err := repository.RelayBatch(ctx, 1000, failing.Publish); err == nil {
		t.Fatal("expected publish error")
	}
	var pending, attempts int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE published_at IS NULL), MIN(attempts) FROM identity.outbox_events WHERE aggregate_id = $1`, venueID).Scan(&pending, &attempts); err != nil {
		t.Fatal(err)
	}
	if pending != 2 || attempts != 1 {
		t.Fatalf("after failure pending=%d attempts=%d", pending, attempts)
	}

	// Two concurrent relays must never publish the same row twice.
	publisher := &capturingPublisher{delay: 50 * time.Millisecond}
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			for {
				count, err := repository.RelayBatch(ctx, 1, publisher.Publish)
				if err != nil {
					t.Error(err)
					return
				}
				if count == 0 {
					return
				}
			}
		}()
	}
	group.Wait()

	seen := map[string]int{}
	var ours []model.OutboxMessage
	for _, message := range publisher.messages {
		seen[message.ID]++
		if message.Key == venueID.String() {
			ours = append(ours, message)
		}
	}
	for id, count := range seen {
		if count != 1 {
			t.Fatalf("event %s published %d times", id, count)
		}
	}
	if len(ours) != 2 || ours[0].Topic != "identity.events" || ours[0].EventType != "identity.venue.upserted.v1" {
		t.Fatalf("published for venue=%+v", ours)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM identity.outbox_events WHERE aggregate_id = $1 AND published_at IS NULL`, venueID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("pending after relay=%d", pending)
	}
	backlog, _, err := repository.Backlog(ctx)
	if err != nil || backlog != 0 {
		t.Fatalf("backlog=%d err=%v", backlog, err)
	}
}
