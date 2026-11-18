package test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	commissionDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/commission"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	commissionPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/commission"
)

func commissionPool(t *testing.T) *pgxpool.Pool {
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
	return pool
}

// The overrides use fresh IDs so the shared PLATFORM rule is never changed.
func TestCommissionRulesInPostgres(t *testing.T) {
	pool := commissionPool(t)
	ctx := context.Background()
	service := commissionDomain.NewService(commissionPostgres.NewRepository(pool), uuid.NewString)
	organization, venue, otherVenue := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actor := model.Actor{ID: uuid.NewString(), IsAdmin: true}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM booking.commission_rule_changes WHERE actor_id = $1`, actor.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.commission_rules WHERE organization_id = $1 OR venue_id = ANY($2::uuid[])`, organization, []string{venue, otherVenue})
	})

	platform, err := service.Resolve(ctx, organization, venue)
	if err != nil || platform.Scope != "PLATFORM" {
		t.Fatalf("platform=%+v err=%v", platform, err)
	}
	orgRule, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "ORGANIZATION", OrganizationID: organization, RateBPS: 300, MaxFeeVND: amount(20_000), Note: "launch deal"})
	if err != nil || orgRule.Version != 1 || orgRule.MaxFeeVND == nil || *orgRule.MaxFeeVND != 20_000 || orgRule.UpdatedBy != actor.ID {
		t.Fatalf("organization rule=%+v err=%v", orgRule, err)
	}
	venueRule, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "VENUE", VenueID: venue, FixedFeeVND: 5_000})
	if err != nil {
		t.Fatal(err)
	}

	// Most specific rule wins.
	for _, test := range []struct{ venue, want string }{{venue, venueRule.ID}, {otherVenue, orgRule.ID}} {
		rule, err := service.Resolve(ctx, organization, test.venue)
		if err != nil || rule.ID != test.want {
			t.Fatalf("venue %s rule=%+v err=%v", test.venue, rule, err)
		}
	}

	// Creating again or editing a stale version conflicts.
	if _, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "VENUE", VenueID: venue, RateBPS: 100}); !errors.Is(err, bookingException.ErrVersionConflict) {
		t.Fatalf("recreate err=%v", err)
	}
	updated, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "VENUE", VenueID: venue, RateBPS: 100, Version: 1})
	if err != nil || updated.ID != venueRule.ID || updated.Version != 2 || updated.RateBPS != 100 || updated.FixedFeeVND != 0 {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	if _, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "VENUE", VenueID: venue, RateBPS: 200, Version: 1}); !errors.Is(err, bookingException.ErrVersionConflict) {
		t.Fatalf("stale err=%v", err)
	}
	if err := service.DeleteRule(ctx, actor, venueRule.ID, 1); !errors.Is(err, bookingException.ErrVersionConflict) {
		t.Fatalf("stale delete err=%v", err)
	}
	if err := service.DeleteRule(ctx, actor, platform.ID, platform.Version); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("platform delete err=%v", err)
	}
	if err := service.DeleteRule(ctx, actor, venueRule.ID, 2); err != nil {
		t.Fatal(err)
	}
	if rule, err := service.Resolve(ctx, organization, venue); err != nil || rule.ID != orgRule.ID {
		t.Fatalf("after delete rule=%+v err=%v", rule, err)
	}
	if err := service.DeleteRule(ctx, actor, venueRule.ID, 2); !errors.Is(err, bookingException.ErrNotFound) {
		t.Fatalf("second delete err=%v", err)
	}

	// Every write is audited with the full rule.
	var upserts, deletes int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE action = 'UPSERT'), COUNT(*) FILTER (WHERE action = 'DELETE')
		FROM booking.commission_rule_changes WHERE actor_id = $1 AND rule->>'scope' <> ''`, actor.ID).Scan(&upserts, &deletes); err != nil || upserts != 3 || deletes != 1 {
		t.Fatalf("changes upserts=%d deletes=%d err=%v", upserts, deletes, err)
	}
}

func TestConcurrentCommissionRuleCreationConflicts(t *testing.T) {
	pool := commissionPool(t)
	ctx := context.Background()
	service := commissionDomain.NewService(commissionPostgres.NewRepository(pool), uuid.NewString)
	venue := uuid.NewString()
	actor := model.Actor{ID: uuid.NewString(), IsAdmin: true}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM booking.commission_rule_changes WHERE actor_id = $1`, actor.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM booking.commission_rules WHERE venue_id = $1`, venue)
	})
	const writers = 6
	results := make([]error, writers)
	var group sync.WaitGroup
	for index := range writers {
		group.Add(1)
		go func() {
			defer group.Done()
			_, results[index] = service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "VENUE", VenueID: venue, RateBPS: int32(100 * (index + 1))})
		}()
	}
	group.Wait()
	created := 0
	for _, err := range results {
		switch {
		case err == nil:
			created++
		case !errors.Is(err, bookingException.ErrVersionConflict):
			t.Fatalf("unexpected err=%v", err)
		}
	}
	if created != 1 {
		t.Fatalf("created=%d results=%v", created, results)
	}
}

func TestHoldSnapshotsCommissionInPostgres(t *testing.T) {
	f := newHoldFixture(t)
	ctx := context.Background()
	service := commissionDomain.NewService(commissionPostgres.NewRepository(f.pool), uuid.NewString)
	actor := model.Actor{ID: uuid.NewString(), IsAdmin: true}
	t.Cleanup(func() {
		_, _ = f.pool.Exec(ctx, `DELETE FROM booking.commission_rule_changes WHERE actor_id = $1`, actor.ID)
		_, _ = f.pool.Exec(ctx, `DELETE FROM booking.commission_rules WHERE venue_id = $1`, f.venue)
	})
	rule, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "VENUE", VenueID: f.venue, RateBPS: 1000, FixedFeeVND: 2_000})
	if err != nil {
		t.Fatal(err)
	}
	held, _, err := f.service.CreateHold(ctx, f.customer, f.hold(600, 690))
	if err != nil {
		t.Fatal(err)
	}
	// 10% of 150,000 + 2,000.
	if held.PlatformFeeVND != 17_000 || held.VenueReceivableVND != 133_000 || held.Commission == nil ||
		held.Commission.RuleID != rule.ID || held.Commission.Scope != "VENUE" || held.Commission.Version != 1 {
		t.Fatalf("held=%+v commission=%+v", held, held.Commission)
	}

	// Later rule changes never touch the booking.
	if _, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "VENUE", VenueID: f.venue, RateBPS: 0, Version: 1}); err != nil {
		t.Fatal(err)
	}
	again, err := f.service.GetMyBooking(ctx, f.customer, held.ID)
	if err != nil || again.PlatformFeeVND != 17_000 || again.VenueReceivableVND != 133_000 || again.Commission.RateBPS != 1000 {
		t.Fatalf("again=%+v err=%v", again, err)
	}
}
