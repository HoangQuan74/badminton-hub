package test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	blockDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/block"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	blockPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/block"
)

type blockFixture struct {
	pool    *pgxpool.Pool
	service *blockDomain.Service
	actor   model.Actor
	court   string
	venue   string
}

func newBlockFixture(t *testing.T) blockFixture {
	t.Helper()
	databaseURL := os.Getenv("TEST_BOOKING_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_BOOKING_DATABASE_URL must point to a disposable migrated database")
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	court, venue, organization := uuid.NewString(), uuid.NewString(), uuid.NewString()
	placement := model.CourtPlacement{CourtID: court, VenueID: venue, OrganizationID: organization, CourtStatus: "ACTIVE", SlotIntervalMinutes: 30, Timezone: "Asia/Ho_Chi_Minh", VenueStatus: "PUBLISHED"}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM booking.court_blocks WHERE id IN (SELECT id FROM booking.court_occupancies WHERE court_id = $1)`, court)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.court_occupancies WHERE court_id = $1`, court)
	})
	actor := model.Actor{ID: uuid.NewString(), VenueScopes: []model.VenueScope{{VenueID: venue, OrganizationID: organization, Role: "venue_staff"}}}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM booking.idempotency_keys WHERE actor_id = $1`, actor.ID)
	})
	service := blockDomain.NewService(blockPostgres.NewRepository(pool), directoryStub{placement: placement}, uuid.NewString).
		WithClock(func() time.Time { return blockTestNow })
	return blockFixture{pool: pool, service: service, actor: actor, court: court, venue: venue}
}

func (f blockFixture) input(start, end int32) blockDomain.CreateBlockInput {
	return blockDomain.CreateBlockInput{CourtID: f.court, LocalDate: "2026-12-03", StartMinute: start, EndMinute: end, Reason: "MAINTENANCE", IdempotencyKey: uuid.NewString()}
}

func TestCourtBlocksPreventOverlapInPostgres(t *testing.T) {
	f := newBlockFixture(t)
	ctx := context.Background()

	first, replayed, err := f.service.CreateBlock(ctx, f.actor, f.input(600, 720))
	if err != nil || replayed || !first.Active {
		t.Fatalf("first=%+v replayed=%v err=%v", first, replayed, err)
	}
	_, _, err = f.service.CreateBlock(ctx, f.actor, f.input(690, 780))
	var conflict *bookingException.CourtTimeConflictError
	if !errors.As(err, &conflict) || !errors.Is(err, bookingException.ErrCourtTimeUnavailable) || len(conflict.Conflicts) != 1 || conflict.Conflicts[0].Kind != "BLOCK" || !conflict.Conflicts[0].StartsAt.Equal(first.StartsAt) {
		t.Fatalf("overlap err=%v conflict=%+v", err, conflict)
	}
	// [10:00,12:00) and [12:00,13:00) touch but do not overlap.
	if _, _, err := f.service.CreateBlock(ctx, f.actor, f.input(720, 780)); err != nil {
		t.Fatalf("touching range err=%v", err)
	}
	if _, _, err := f.service.CreateBlock(ctx, f.actor, f.input(540, 600)); err != nil {
		t.Fatalf("touching before err=%v", err)
	}

	listed, err := f.service.ListBlocks(ctx, f.actor, f.venue, "2026-12-03")
	if err != nil || len(listed) != 3 || listed[0].StartMinute != 540 {
		t.Fatalf("listed=%+v err=%v", listed, err)
	}

	released, err := f.service.ReleaseBlock(ctx, f.actor, first.ID)
	if err != nil || released.Active || released.ReleasedAt == nil {
		t.Fatalf("released=%+v err=%v", released, err)
	}
	if _, err := f.service.ReleaseBlock(ctx, f.actor, first.ID); !errors.Is(err, bookingException.ErrBlockAlreadyReleased) {
		t.Fatalf("second release err=%v", err)
	}
	if _, _, err := f.service.CreateBlock(ctx, f.actor, f.input(630, 690)); err != nil {
		t.Fatalf("re-block released time err=%v", err)
	}
	if _, err := f.service.ReleaseBlock(ctx, f.actor, uuid.NewString()); !errors.Is(err, bookingException.ErrNotFound) {
		t.Fatalf("unknown release err=%v", err)
	}
}

func TestConcurrentBlocksForSameTimeAllowExactlyOne(t *testing.T) {
	f := newBlockFixture(t)
	const workers = 8
	var group sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := f.service.CreateBlock(context.Background(), f.actor, f.input(900, 960))
			errs <- err
		}()
	}
	group.Wait()
	close(errs)
	succeeded, conflicted := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, bookingException.ErrCourtTimeUnavailable):
			conflicted++
		default:
			t.Fatalf("unexpected err=%v", err)
		}
	}
	if succeeded != 1 || conflicted != workers-1 {
		t.Fatalf("succeeded=%d conflicted=%d", succeeded, conflicted)
	}
}

func TestCreateBlockIsIdempotent(t *testing.T) {
	f := newBlockFixture(t)
	ctx := context.Background()
	input := f.input(1080, 1140)

	// Concurrent retries with one key create one block and replay it.
	const workers = 5
	var group sync.WaitGroup
	results := make(chan model.CourtBlock, workers)
	errs := make(chan error, workers)
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			block, _, err := f.service.CreateBlock(ctx, f.actor, input)
			results <- block
			errs <- err
		}()
	}
	group.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("retry err=%v", err)
		}
	}
	ids := map[string]bool{}
	for block := range results {
		ids[block.ID] = true
	}
	if len(ids) != 1 {
		t.Fatalf("blocks created=%d", len(ids))
	}

	block, replayed, err := f.service.CreateBlock(ctx, f.actor, input)
	if err != nil || !replayed || !ids[block.ID] {
		t.Fatalf("replay=%v block=%s err=%v", replayed, block.ID, err)
	}
	changed := input
	changed.Note = "different body"
	if _, _, err := f.service.CreateBlock(ctx, f.actor, changed); !errors.Is(err, bookingException.ErrIdempotencyKeyReused) {
		t.Fatalf("reused key err=%v", err)
	}

	// A conflicting request does not consume its key; it can be retried later.
	blocked := f.input(1080, 1110)
	if _, _, err := f.service.CreateBlock(ctx, f.actor, blocked); !errors.Is(err, bookingException.ErrCourtTimeUnavailable) {
		t.Fatalf("conflict err=%v", err)
	}
	if _, err := f.service.ReleaseBlock(ctx, f.actor, block.ID); err != nil {
		t.Fatal(err)
	}
	if _, replayed, err := f.service.CreateBlock(ctx, f.actor, blocked); err != nil || replayed {
		t.Fatalf("retry after release replayed=%v err=%v", replayed, err)
	}
}
