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
	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	blockPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/block"
	bookingPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/booking"
	commissionPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/commission"
)

type holdFixture struct {
	pool     *pgxpool.Pool
	service  *bookingDomain.Service
	blocks   *blockDomain.Service
	catalog  *catalogStub
	customer model.Actor
	staff    model.Actor
	court    string
	venue    string
	date     string
}

func newHoldFixture(t *testing.T) holdFixture {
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
	customer := model.Actor{ID: uuid.NewString()}
	staff := model.Actor{ID: uuid.NewString(), VenueScopes: []model.VenueScope{{VenueID: venue, OrganizationID: organization, Role: "venue_staff"}}}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM booking.outbox_events WHERE aggregate_id IN (SELECT id FROM booking.bookings WHERE court_id = $1)`, court)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.booking_transitions WHERE booking_id IN (SELECT id FROM booking.bookings WHERE court_id = $1)`, court)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.bookings WHERE court_id = $1`, court)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.court_blocks WHERE id IN (SELECT id FROM booking.court_occupancies WHERE court_id = $1)`, court)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.court_occupancies WHERE court_id = $1`, court)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.idempotency_keys WHERE actor_id = ANY($1::uuid[])`, []string{customer.ID, staff.ID})
	})
	placement := model.CourtPlacement{CourtID: court, VenueID: venue, OrganizationID: organization, CourtStatus: "ACTIVE", SlotIntervalMinutes: 30, Timezone: "Asia/Ho_Chi_Minh", VenueStatus: "PUBLISHED"}
	catalog := &catalogStub{placement: placement}
	return holdFixture{
		pool:     pool,
		service:  bookingDomain.NewService(bookingPostgres.NewRepository(pool), catalog, commissionPostgres.NewRepository(pool), 5*time.Minute, uuid.NewString),
		blocks:   blockDomain.NewService(blockPostgres.NewRepository(pool), directoryStub{placement: placement}, uuid.NewString),
		catalog:  catalog,
		customer: customer,
		staff:    staff,
		court:    court,
		venue:    venue,
		date:     time.Now().In(ho).AddDate(0, 0, 14).Format("2006-01-02"),
	}
}

func (f holdFixture) hold(start, end int32) bookingDomain.CreateHoldInput {
	return bookingDomain.CreateHoldInput{CourtID: f.court, LocalDate: f.date, StartMinute: start, EndMinute: end, IdempotencyKey: uuid.NewString()}
}

func (f holdFixture) expireNow(t *testing.T, bookingID string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `UPDATE booking.bookings SET hold_expires_at = NOW() - interval '1 second' WHERE id = $1`, bookingID); err != nil {
		t.Fatal(err)
	}
}

func TestHoldLifecycleInPostgres(t *testing.T) {
	f := newHoldFixture(t)
	ctx := context.Background()

	first, replayed, err := f.service.CreateHold(ctx, f.customer, f.hold(600, 690))
	if err != nil || replayed || first.Status != "PENDING_PAYMENT" || first.HoldExpiresAt == nil || time.Until(*first.HoldExpiresAt) > 5*time.Minute ||
		len(first.PriceLines) != 1 || first.TotalAmountVND != 150_000 || first.CustomerID != f.customer.ID {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	var transitions int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM booking.booking_transitions WHERE booking_id = $1 AND from_status IS NULL AND to_status = 'PENDING_PAYMENT' AND actor_type = 'CUSTOMER'`, first.ID).Scan(&transitions); err != nil || transitions != 1 {
		t.Fatalf("creation transition=%d err=%v", transitions, err)
	}

	other := model.Actor{ID: uuid.NewString()}
	t.Cleanup(func() { _, _ = f.pool.Exec(ctx, `DELETE FROM booking.idempotency_keys WHERE actor_id = $1`, other.ID) })
	if _, _, err := f.service.CreateHold(ctx, other, f.hold(660, 720)); !errors.Is(err, bookingException.ErrBookingSlotUnavailable) {
		t.Fatalf("overlap err=%v", err)
	}
	if _, _, err := f.service.CreateHold(ctx, other, f.hold(690, 720)); err != nil {
		t.Fatalf("touching hold err=%v", err)
	}
	// Holds and blocks share one timeline.
	if _, _, err := f.blocks.CreateBlock(ctx, f.staff, blockDomain.CreateBlockInput{CourtID: f.court, LocalDate: f.date, StartMinute: 630, EndMinute: 660, Reason: "OTHER", IdempotencyKey: uuid.NewString()}); !errors.Is(err, bookingException.ErrCourtTimeUnavailable) {
		t.Fatalf("block over hold err=%v", err)
	}

	// An overdue hold is expired lazily when someone needs the time.
	f.expireNow(t, first.ID)
	second, _, err := f.service.CreateHold(ctx, other, f.hold(600, 660))
	if err != nil {
		t.Fatalf("hold after expiry err=%v", err)
	}
	expired, err := f.service.GetMyBooking(ctx, f.customer, first.ID)
	if err != nil || expired.Status != "EXPIRED" || expired.HoldExpiresAt != nil {
		t.Fatalf("expired=%+v err=%v", expired, err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM booking.booking_transitions WHERE booking_id = $1 AND to_status = 'EXPIRED' AND actor_type = 'SYSTEM'`, first.ID).Scan(&transitions); err != nil || transitions != 1 {
		t.Fatalf("expiry transition=%d err=%v", transitions, err)
	}

	// Cron expiry.
	f.expireNow(t, second.ID)
	count, skipped, err := f.service.ExpireHolds(ctx, 100)
	if err != nil || skipped || count < 1 {
		t.Fatalf("expire count=%d skipped=%v err=%v", count, skipped, err)
	}
	var active bool
	if err := f.pool.QueryRow(ctx, `SELECT active FROM booking.court_occupancies WHERE id = $1`, second.ID).Scan(&active); err != nil || active {
		t.Fatalf("occupancy still active=%v err=%v", active, err)
	}

	payable, err := f.service.GetPayableBooking(ctx, second.ID)
	if err != nil || payable.Payable || payable.Booking.Status != "EXPIRED" {
		t.Fatalf("payable=%+v err=%v", payable, err)
	}
	if _, err := f.service.GetMyBooking(ctx, f.customer, second.ID); !errors.Is(err, bookingException.ErrNotFound) {
		t.Fatalf("other customer's booking err=%v", err)
	}
}

func TestHoldIdempotencyAndConcurrency(t *testing.T) {
	f := newHoldFixture(t)
	ctx := context.Background()
	input := f.hold(900, 960)

	first, _, err := f.service.CreateHold(ctx, f.customer, input)
	if err != nil {
		t.Fatal(err)
	}
	replay, replayed, err := f.service.CreateHold(ctx, f.customer, input)
	if err != nil || !replayed || replay.ID != first.ID {
		t.Fatalf("replay=%v id=%s err=%v", replayed, replay.ID, err)
	}
	changed := input
	changed.EndMinute = 990
	if _, _, err := f.service.CreateHold(ctx, f.customer, changed); !errors.Is(err, bookingException.ErrIdempotencyKeyReused) {
		t.Fatalf("reused key err=%v", err)
	}

	const workers = 8
	var group sync.WaitGroup
	results := make(chan error, workers)
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			actor := model.Actor{ID: uuid.NewString()}
			defer func() { _, _ = f.pool.Exec(ctx, `DELETE FROM booking.idempotency_keys WHERE actor_id = $1`, actor.ID) }()
			_, _, err := f.service.CreateHold(ctx, actor, f.hold(1080, 1140))
			results <- err
		}()
	}
	group.Wait()
	close(results)
	succeeded := 0
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, bookingException.ErrBookingSlotUnavailable):
			t.Fatalf("unexpected err=%v", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("succeeded=%d", succeeded)
	}
}

func TestAvailabilityAndHistoryInPostgres(t *testing.T) {
	f := newHoldFixture(t)
	ctx := context.Background()
	date, _ := time.ParseInLocation("2006-01-02", f.date, ho)
	slot := func(start int32) model.PricedSlot {
		return model.PricedSlot{CourtID: f.court, CourtName: "A", StartMinute: start, EndMinute: start + 60, StartsAt: date.Add(time.Duration(start) * time.Minute), EndsAt: date.Add(time.Duration(start+60) * time.Minute), TotalVND: 100_000}
	}
	f.catalog.slots = []model.VenueSlots{{VenueID: f.venue, Timezone: "Asia/Ho_Chi_Minh", LocalDate: f.date, Slots: []model.PricedSlot{slot(360), slot(420), slot(480)}}}

	held, _, err := f.service.CreateHold(ctx, f.customer, f.hold(420, 480))
	if err != nil {
		t.Fatal(err)
	}
	stale, _, err := f.service.CreateHold(ctx, f.customer, f.hold(480, 540))
	if err != nil {
		t.Fatal(err)
	}
	f.expireNow(t, stale.ID) // overdue but not yet expired by Cron: must not hide the slot

	availability, err := f.service.GetAvailability(ctx, f.venue, f.date, 60)
	starts := []int32{}
	for _, item := range availability.Slots {
		starts = append(starts, item.StartMinute)
	}
	if err != nil || len(starts) != 2 || starts[0] != 360 || starts[1] != 480 {
		t.Fatalf("free starts=%v err=%v", starts, err)
	}

	page, next, err := f.service.ListMyBookings(ctx, f.customer, 1, "")
	if err != nil || len(page) != 1 || page[0].ID != stale.ID || next == "" {
		t.Fatalf("page=%+v next=%q err=%v", page, next, err)
	}
	rest, next, err := f.service.ListMyBookings(ctx, f.customer, 5, next)
	if err != nil || len(rest) != 1 || rest[0].ID != held.ID || next != "" {
		t.Fatalf("rest=%+v next=%q err=%v", rest, next, err)
	}
}
