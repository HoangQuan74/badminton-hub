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
	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/pricing"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	kafkaMessaging "github.com/kainguyen/badminton-hub/be/services/catalog/internal/messaging/kafka"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	courtPostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/court"
	schedulePostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/schedule"
)

type scheduleFixture struct {
	pool         *pgxpool.Pool
	repository   *schedulePostgres.Repository
	courts       *courtPostgres.Repository
	schedules    *schedule.Service
	pricing      *pricing.Service
	organization string
	venue        string
	owner        model.Actor
	staff        model.Actor
}

// Fixed clock: Wednesday 2026-12-02 09:00 in Asia/Ho_Chi_Minh.
var scheduleTestNow = time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC)

func newScheduleFixture(t *testing.T) scheduleFixture {
	t.Helper()
	databaseURL := os.Getenv("TEST_CATALOG_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_CATALOG_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	organization, venue := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM catalog.pricing_rules WHERE venue_id = $1`, venue)
		_, _ = pool.Exec(ctx, `DELETE FROM catalog.operating_hour_exceptions WHERE venue_id = $1`, venue)
		_, _ = pool.Exec(ctx, `DELETE FROM catalog.operating_hours WHERE venue_id = $1`, venue)
		_, _ = pool.Exec(ctx, `DELETE FROM catalog.courts WHERE venue_id = $1`, venue)
		_, _ = pool.Exec(ctx, `DELETE FROM catalog.venue_schedules WHERE venue_id = $1`, venue)
	})
	repository := schedulePostgres.NewRepository(pool)
	courts := courtPostgres.NewRepository(pool)
	scope := func(role string) model.Actor {
		return model.Actor{ID: uuid.NewString(), VenueScopes: []model.VenueScope{{OrganizationID: organization, VenueID: venue, Role: role}}}
	}
	return scheduleFixture{
		pool:         pool,
		repository:   repository,
		courts:       courts,
		schedules:    schedule.NewService(repository).WithClock(func() time.Time { return scheduleTestNow }),
		pricing:      pricing.NewService(repository, courts),
		organization: organization,
		venue:        venue,
		owner:        scope("tenant_owner"),
		staff:        scope("venue_staff"),
	}
}

func (f scheduleFixture) project(t *testing.T, timezone, status string, version int64) bool {
	t.Helper()
	applied, err := f.schedules.ApplyVenueProjection(context.Background(), model.VenueProjection{
		VenueID: f.venue, OrganizationID: f.organization, Timezone: timezone, Status: status, Version: version,
	})
	if err != nil {
		t.Fatal(err)
	}
	return applied
}

func TestVenueProjectionIsLastWriteWins(t *testing.T) {
	f := newScheduleFixture(t)
	ctx := context.Background()

	if _, err := f.schedules.GetTenantSchedule(ctx, f.owner, f.venue); !errors.Is(err, catalogException.ErrVenueNotSynced) {
		t.Fatalf("before projection err=%v", err)
	}
	if !f.project(t, "Asia/Ho_Chi_Minh", "DRAFT", 2) {
		t.Fatal("first event not applied")
	}
	if f.project(t, "Asia/Bangkok", "DRAFT", 1) || f.project(t, "Asia/Bangkok", "DRAFT", 2) {
		t.Fatal("stale or duplicate event applied")
	}
	if !f.project(t, "Asia/Bangkok", "PUBLISHED", 3) {
		t.Fatal("newer event not applied")
	}
	current, err := f.schedules.GetTenantSchedule(ctx, f.staff, f.venue)
	if err != nil || current.Timezone != "Asia/Bangkok" || current.VenueStatus != "PUBLISHED" {
		t.Fatalf("schedule=%+v err=%v", current, err)
	}

	// The Kafka handler applies the same envelope Identity writes.
	message := []byte(`{"event_id":"` + uuid.NewString() + `","event_type":"identity.venue.upserted.v1","payload":{"venue_id":"` + f.venue + `","organization_id":"` + f.organization + `","timezone":"Asia/Ho_Chi_Minh","status":"ARCHIVED","version":4}}`)
	if err := kafkaMessaging.HandleMessage(ctx, f.schedules, message); err != nil {
		t.Fatal(err)
	}
	if _, err := f.schedules.GetTenantSchedule(ctx, f.owner, f.venue); !errors.Is(err, catalogException.ErrNotFound) {
		t.Fatalf("archived venue err=%v", err)
	}
}

func TestOperatingHoursAndExceptions(t *testing.T) {
	f := newScheduleFixture(t)
	ctx := context.Background()
	f.project(t, "Asia/Ho_Chi_Minh", "PUBLISHED", 1)
	week := []model.OperatingDay{{DayOfWeek: 3, OpensMinute: 360, ClosesMinute: 1320}, {DayOfWeek: 6, OpensMinute: 300, ClosesMinute: 1380}}

	if _, err := f.schedules.ReplaceOperatingHours(ctx, f.staff, f.venue, 0, week); !errors.Is(err, catalogException.ErrForbidden) {
		t.Fatalf("staff replace err=%v", err)
	}
	saved, err := f.schedules.ReplaceOperatingHours(ctx, f.owner, f.venue, 0, week)
	if err != nil || saved.HoursVersion != 1 || len(saved.Days) != 2 {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
	if _, err := f.schedules.ReplaceOperatingHours(ctx, f.owner, f.venue, 0, week[:1]); !errors.Is(err, catalogException.ErrVersionConflict) {
		t.Fatalf("stale version err=%v", err)
	}

	// Concurrent writers with the same version: exactly one wins.
	var group sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := f.schedules.ReplaceOperatingHours(ctx, f.owner, f.venue, 1, week[:1])
			results <- err
		}()
	}
	group.Wait()
	close(results)
	conflicts := 0
	for err := range results {
		if errors.Is(err, catalogException.ErrVersionConflict) {
			conflicts++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if conflicts != 1 {
		t.Fatalf("conflicts=%d", conflicts)
	}

	if _, err := f.schedules.CreateScheduleException(ctx, f.owner, f.venue, schedule.CreateExceptionInput{LocalDate: "2026-12-01", IsClosed: true}); !errors.Is(err, catalogException.ErrInvalidInput) {
		t.Fatalf("past date err=%v", err)
	}
	holiday, err := f.schedules.CreateScheduleException(ctx, f.owner, f.venue, schedule.CreateExceptionInput{LocalDate: "2026-12-02", IsClosed: true, Reason: "  Bảo trì  "})
	if err != nil || holiday.Reason != "Bảo trì" || holiday.LocalDate != "2026-12-02" {
		t.Fatalf("holiday=%+v err=%v", holiday, err)
	}
	if _, err := f.schedules.CreateScheduleException(ctx, f.owner, f.venue, schedule.CreateExceptionInput{LocalDate: "2026-12-02", OpensMinute: 600, ClosesMinute: 720}); !errors.Is(err, catalogException.ErrExceptionDateExists) {
		t.Fatalf("duplicate date err=%v", err)
	}
	if _, err := f.schedules.CreateScheduleException(ctx, f.owner, f.venue, schedule.CreateExceptionInput{LocalDate: "2026-12-09", OpensMinute: 700, ClosesMinute: 600}); !errors.Is(err, catalogException.ErrInvalidOperatingHours) {
		t.Fatalf("inverted hours err=%v", err)
	}
	current, err := f.schedules.GetTenantSchedule(ctx, f.staff, f.venue)
	if err != nil || len(current.Exceptions) != 1 {
		t.Fatalf("schedule=%+v err=%v", current, err)
	}

	stranger := model.Actor{ID: uuid.NewString(), VenueScopes: []model.VenueScope{{OrganizationID: uuid.NewString(), VenueID: uuid.NewString(), Role: "tenant_owner"}}}
	if err := f.schedules.DeleteScheduleException(ctx, stranger, holiday.ID); !errors.Is(err, catalogException.ErrNotFound) {
		t.Fatalf("stranger delete err=%v", err)
	}
	if err := f.schedules.DeleteScheduleException(ctx, f.owner, holiday.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.schedules.DeleteScheduleException(ctx, f.owner, holiday.ID); !errors.Is(err, catalogException.ErrNotFound) {
		t.Fatalf("second delete err=%v", err)
	}
}

func TestPricingRulesAndQuote(t *testing.T) {
	f := newScheduleFixture(t)
	ctx := context.Background()
	f.project(t, "Asia/Ho_Chi_Minh", "PUBLISHED", 1)
	court, err := f.courts.CreateCourt(ctx, courtDomain.CreateCourtParams{OrganizationID: f.organization, VenueID: f.venue, Name: "Sân A", SlotIntervalMinutes: 30})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.schedules.ReplaceOperatingHours(ctx, f.owner, f.venue, 0, []model.OperatingDay{
		{DayOfWeek: 3, OpensMinute: 360, ClosesMinute: 1320},
		{DayOfWeek: 6, OpensMinute: 360, ClosesMinute: 1320},
	}); err != nil {
		t.Fatal(err)
	}

	initial, err := f.pricing.GetTenantPricingRules(ctx, f.staff, f.venue)
	if err != nil || initial.Version != 0 || len(initial.Uncovered) != 2 {
		t.Fatalf("initial=%+v err=%v", initial, err)
	}
	rules := []model.PricingRule{
		{DayType: "weekday", StartMinute: 360, EndMinute: 1320, PricePerHourVND: 100_000},
		{DayType: "WEEKDAY", StartMinute: 1020, EndMinute: 1260, PricePerHourVND: 150_000, Priority: 10},
	}
	if _, err := f.pricing.ReplacePricingRules(ctx, f.staff, f.venue, 0, rules); !errors.Is(err, catalogException.ErrForbidden) {
		t.Fatalf("staff replace err=%v", err)
	}
	if _, err := f.pricing.ReplacePricingRules(ctx, f.owner, f.venue, 0, append(rules, model.PricingRule{CourtID: uuid.NewString(), DayType: "WEEKDAY", StartMinute: 360, EndMinute: 400, PricePerHourVND: 1})); !errors.Is(err, catalogException.ErrInvalidInput) {
		t.Fatalf("foreign court err=%v", err)
	}
	saved, err := f.pricing.ReplacePricingRules(ctx, f.owner, f.venue, 0, rules)
	if err != nil || saved.Version != 1 || len(saved.Rules) != 2 || len(saved.Uncovered) != 1 || saved.Uncovered[0].DayType != "WEEKEND" {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
	if _, err := f.pricing.ReplacePricingRules(ctx, f.owner, f.venue, 0, rules); !errors.Is(err, catalogException.ErrVersionConflict) {
		t.Fatalf("stale pricing err=%v", err)
	}

	quote := func(date string, start, end int32) (model.PriceQuote, error) {
		return f.pricing.QuoteTenantPrice(ctx, f.staff, f.venue, pricing.QuoteInput{CourtID: court.ID, LocalDate: date, StartMinute: start, EndMinute: end})
	}
	result, err := quote("2026-12-09", 990, 1110) // Wednesday 16:30-18:30
	if err != nil || result.TotalVND != 50_000+225_000 || len(result.Lines) != 2 || result.StartsAt.Format(time.RFC3339) != "2026-12-09T09:30:00Z" || result.PricingVersion != 1 {
		t.Fatalf("quote=%+v err=%v", result, err)
	}
	if _, err := quote("2026-12-12", 600, 660); !errors.Is(err, catalogException.ErrPriceNotConfigured) {
		t.Fatalf("weekend without price err=%v", err)
	}
	if _, err := quote("2026-12-10", 600, 660); !errors.Is(err, catalogException.ErrOutsideOperatingHours) {
		t.Fatalf("closed Thursday err=%v", err)
	}
	if _, err := quote("2026-12-09", 300, 420); !errors.Is(err, catalogException.ErrOutsideOperatingHours) {
		t.Fatalf("before opening err=%v", err)
	}
	if _, err := quote("2026-12-09", 375, 435); !errors.Is(err, catalogException.ErrInvalidSlotAlignment) {
		t.Fatalf("misaligned start err=%v", err)
	}
	if _, err := quote("2026-12-09", 360, 405); !errors.Is(err, catalogException.ErrInvalidSlotAlignment) {
		t.Fatalf("misaligned duration err=%v", err)
	}
	if _, err := f.schedules.CreateScheduleException(ctx, f.owner, f.venue, schedule.CreateExceptionInput{LocalDate: "2026-12-16", IsClosed: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := quote("2026-12-16", 600, 660); !errors.Is(err, catalogException.ErrOutsideOperatingHours) {
		t.Fatalf("holiday err=%v", err)
	}
	if _, err := f.pricing.QuoteTenantPrice(ctx, f.staff, uuid.NewString(), pricing.QuoteInput{CourtID: court.ID, LocalDate: "2026-12-09", StartMinute: 600, EndMinute: 660}); !errors.Is(err, catalogException.ErrNotFound) {
		t.Fatalf("wrong venue err=%v", err)
	}

	placement, err := f.pricing.GetCourtPlacement(ctx, court.ID)
	if err != nil || placement.VenueID != f.venue || placement.OrganizationID != f.organization || placement.Timezone != "Asia/Ho_Chi_Minh" || placement.SlotIntervalMinutes != 30 {
		t.Fatalf("placement=%+v err=%v", placement, err)
	}
	booking, err := f.pricing.QuoteForCourt(ctx, pricing.QuoteInput{CourtID: court.ID, LocalDate: "2026-12-09", StartMinute: 600, EndMinute: 660})
	if err != nil || booking.TotalVND != 100_000 {
		t.Fatalf("booking quote=%+v err=%v", booking, err)
	}
}
