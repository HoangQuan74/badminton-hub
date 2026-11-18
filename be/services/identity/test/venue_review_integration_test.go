package identitytest

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	venueDomain "github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/venue"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	venuePostgres "github.com/kainguyen/badminton-hub/be/services/identity/internal/repository/postgres/venue"
)

func TestVenuePublicationReview(t *testing.T) {
	pool := staffTestPool(t)
	ctx := context.Background()
	organizationID, venueID := outboxTestVenue(t, pool)
	owner := tenantCreateTestUser(t, pool)
	if _, err := pool.Exec(ctx, `INSERT INTO identity.organization_members (organization_id, user_id, role, status) VALUES ($1, $2, 'tenant_owner', 'ACTIVE')`, organizationID, owner.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM identity.venue_reviews WHERE venue_id = $1`, venueID)
		_, _ = pool.Exec(ctx, `DELETE FROM identity.organization_members WHERE organization_id = $1`, organizationID)
	})
	service := venueDomain.NewService(venuePostgres.NewRepository(pool))
	admin := uuid.NewString()

	stranger := tenantCreateTestUser(t, pool)
	if _, err := service.SubmitVenue(ctx, stranger.ID, venueID.String()); !errors.Is(err, identityException.ErrTenantForbidden) {
		t.Fatalf("stranger submit err=%v", err)
	}
	if _, err := service.ReviewVenue(ctx, admin, venueID.String(), "PUBLISHED", ""); !errors.Is(err, identityException.ErrVenueStateConflict) {
		t.Fatalf("review draft err=%v", err)
	}

	submitted, err := service.SubmitVenue(ctx, owner.ID, venueID.String())
	if err != nil || submitted.Status != "PENDING_APPROVAL" {
		t.Fatalf("submitted=%+v err=%v", submitted, err)
	}
	if _, err := service.SubmitVenue(ctx, owner.ID, venueID.String()); !errors.Is(err, identityException.ErrVenueStateConflict) {
		t.Fatalf("second submit err=%v", err)
	}
	queue, err := service.ListVenuesForReview(ctx, "")
	found := false
	for _, item := range queue {
		if item.ID == venueID.String() {
			found = item.OrganizationName == "Outbox test"
		}
	}
	if err != nil || !found {
		t.Fatalf("queue err=%v found=%v", err, found)
	}

	if _, err := service.ReviewVenue(ctx, admin, venueID.String(), "ARCHIVED", ""); !errors.Is(err, identityException.ErrTenantInvalidInput) {
		t.Fatalf("invalid decision err=%v", err)
	}
	returned, err := service.ReviewVenue(ctx, admin, venueID.String(), "DRAFT", "Thiếu ảnh")
	if err != nil || returned.Status != "DRAFT" {
		t.Fatalf("returned=%+v err=%v", returned, err)
	}
	if _, err := service.SubmitVenue(ctx, owner.ID, venueID.String()); err != nil {
		t.Fatal(err)
	}
	published, err := service.ReviewVenue(ctx, admin, venueID.String(), "PUBLISHED", "OK")
	if err != nil || published.Status != "PUBLISHED" {
		t.Fatalf("published=%+v err=%v", published, err)
	}
	if _, err := service.ReviewVenue(ctx, admin, uuid.NewString(), "PUBLISHED", ""); !errors.Is(err, identityException.ErrTenantNotFound) {
		t.Fatalf("unknown venue err=%v", err)
	}

	var reviews int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM identity.venue_reviews WHERE venue_id = $1`, venueID).Scan(&reviews); err != nil || reviews != 4 {
		t.Fatalf("reviews=%d err=%v", reviews, err)
	}
	// Every status change reaches Catalog through the outbox.
	events := venueEvents(t, pool, venueID)
	if last := events[len(events)-1]; last.Payload.Status != "PUBLISHED" || last.Payload.Version != 5 {
		t.Fatalf("last event=%+v", last.Payload)
	}

	results, err := service.SearchPublicVenues(ctx, "outbox venue")
	if err != nil || len(results) == 0 {
		t.Fatalf("search err=%v results=%d", err, len(results))
	}
	if results, err := service.SearchPublicVenues(ctx, "%"); err != nil || len(results) != 0 {
		t.Fatalf("wildcard must match literally: err=%v results=%d", err, len(results))
	}
}
