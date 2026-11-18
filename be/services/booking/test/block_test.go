package test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	blockDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/block"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

type directoryStub struct {
	placement model.CourtPlacement
	err       error
}

func (d directoryStub) GetCourtPlacement(context.Context, string) (model.CourtPlacement, error) {
	return d.placement, d.err
}

type blockRepositoryStub struct {
	created   []blockDomain.CreateBlockParams
	listVenue string
	listOrg   string
	current   model.CourtBlock
	released  int
}

func (r *blockRepositoryStub) CreateBlock(_ context.Context, params blockDomain.CreateBlockParams) (model.CourtBlock, bool, error) {
	r.created = append(r.created, params)
	return params.Block, false, nil
}
func (r *blockRepositoryStub) GetBlock(context.Context, string) (model.CourtBlock, error) {
	return r.current, nil
}
func (r *blockRepositoryStub) ListBlocks(_ context.Context, venueID, organizationID, _ string) ([]model.CourtBlock, error) {
	r.listVenue, r.listOrg = venueID, organizationID
	return nil, nil
}
func (r *blockRepositoryStub) ReleaseBlock(context.Context, string, string, string) (model.CourtBlock, error) {
	r.released++
	return r.current, nil
}

// Wednesday 2026-12-02 09:00 in Asia/Ho_Chi_Minh.
var blockTestNow = time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC)

func activePlacement() model.CourtPlacement {
	return model.CourtPlacement{CourtID: "court", VenueID: "venue", OrganizationID: "org", CourtStatus: "ACTIVE", SlotIntervalMinutes: 30, Timezone: "Asia/Ho_Chi_Minh", VenueStatus: "PUBLISHED"}
}

func actorWith(role, venue, organization string) model.Actor {
	return model.Actor{ID: "user", VenueScopes: []model.VenueScope{{VenueID: venue, OrganizationID: organization, Role: role}}}
}

func validBlockInput() blockDomain.CreateBlockInput {
	return blockDomain.CreateBlockInput{CourtID: "court", LocalDate: "2026-12-02", StartMinute: 600, EndMinute: 720, Reason: "maintenance", Note: "  Thay lưới  ", IdempotencyKey: "key-12345678"}
}

func TestCreateBlockAuthorizationAndValidation(t *testing.T) {
	staff := actorWith("venue_staff", "venue", "org")
	tests := []struct {
		name      string
		actor     model.Actor
		placement model.CourtPlacement
		dirErr    error
		change    func(*blockDomain.CreateBlockInput)
		wantErr   error
	}{
		{name: "venue staff may block", actor: staff},
		{name: "tenant owner may block", actor: actorWith("tenant_owner", "venue", "org")},
		{name: "staff of another venue sees not found", actor: actorWith("tenant_owner", "other", "org"), wantErr: bookingException.ErrNotFound},
		{name: "scope with mismatched tenant sees not found", actor: actorWith("tenant_owner", "venue", "other-org"), wantErr: bookingException.ErrNotFound},
		{name: "admin has no tenant scope", actor: model.Actor{ID: "admin", IsAdmin: true, VenueScopes: staff.VenueScopes}, wantErr: bookingException.ErrNotFound},
		{name: "anonymous", actor: model.Actor{}, wantErr: bookingException.ErrForbidden},
		{name: "inactive court", actor: staff, placement: func() model.CourtPlacement { p := activePlacement(); p.CourtStatus = "INACTIVE"; return p }(), wantErr: bookingException.ErrNotFound},
		{name: "archived venue", actor: staff, placement: func() model.CourtPlacement { p := activePlacement(); p.VenueStatus = "ARCHIVED"; return p }(), wantErr: bookingException.ErrNotFound},
		{name: "catalog unavailable", actor: staff, dirErr: bookingException.ErrDependencyUnavailable, wantErr: bookingException.ErrDependencyUnavailable},
		{name: "start in the past", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.StartMinute = 480 }, wantErr: bookingException.ErrInvalidInput},
		{name: "start exactly now", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.StartMinute = 540 }, wantErr: bookingException.ErrInvalidInput},
		{name: "end before start", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.StartMinute, i.EndMinute = 720, 600 }, wantErr: bookingException.ErrInvalidInput},
		{name: "not 15 minute aligned", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.EndMinute = 710 }, wantErr: bookingException.ErrInvalidInput},
		{name: "past midnight", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.EndMinute = 1455 }, wantErr: bookingException.ErrInvalidInput},
		{name: "unknown reason", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.Reason = "PARTY" }, wantErr: bookingException.ErrInvalidInput},
		{name: "note too long", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.Note = strings.Repeat("ư", 501) }, wantErr: bookingException.ErrInvalidInput},
		{name: "short idempotency key", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.IdempotencyKey = "short" }, wantErr: bookingException.ErrInvalidInput},
		{name: "bad date", actor: staff, change: func(i *blockDomain.CreateBlockInput) { i.LocalDate = "02/12/2026" }, wantErr: bookingException.ErrInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			placement := test.placement
			if placement.CourtID == "" {
				placement = activePlacement()
			}
			repository := &blockRepositoryStub{}
			service := blockDomain.NewService(repository, directoryStub{placement: placement, err: test.dirErr}, func() string { return "block-id" }).WithClock(func() time.Time { return blockTestNow })
			input := validBlockInput()
			if test.change != nil {
				test.change(&input)
			}
			_, _, err := service.CreateBlock(context.Background(), test.actor, input)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("err=%v want %v", err, test.wantErr)
			}
			if (err == nil) != (len(repository.created) == 1) {
				t.Fatalf("repository calls=%d", len(repository.created))
			}
		})
	}
}

func TestCreateBlockConvertsVenueTimeAndHashesBusinessFields(t *testing.T) {
	repository := &blockRepositoryStub{}
	service := blockDomain.NewService(repository, directoryStub{placement: activePlacement()}, func() string { return "block-id" }).WithClock(func() time.Time { return blockTestNow })
	actor := actorWith("venue_staff", "venue", "org")

	block, _, err := service.CreateBlock(context.Background(), actor, validBlockInput())
	if err != nil {
		t.Fatal(err)
	}
	if block.StartsAt.Format(time.RFC3339) != "2026-12-02T03:00:00Z" || block.EndsAt.Format(time.RFC3339) != "2026-12-02T05:00:00Z" {
		t.Fatalf("utc range %s - %s", block.StartsAt, block.EndsAt)
	}
	if block.Reason != "MAINTENANCE" || block.Note != "Thay lưới" || block.VenueID != "venue" || block.OrganizationID != "org" || block.CreatedBy != "user" {
		t.Fatalf("block=%+v", block)
	}

	// Whitespace-only differences in a retry keep the same hash; real changes do not.
	retry := validBlockInput()
	retry.Note = "Thay lưới"
	retry.Reason = " MAINTENANCE "
	if _, _, err := service.CreateBlock(context.Background(), actor, retry); err != nil {
		t.Fatal(err)
	}
	changed := validBlockInput()
	changed.EndMinute = 750
	if _, _, err := service.CreateBlock(context.Background(), actor, changed); err != nil {
		t.Fatal(err)
	}
	if repository.created[0].RequestHash != repository.created[1].RequestHash || repository.created[0].RequestHash == repository.created[2].RequestHash {
		t.Fatal("request hash does not track business fields")
	}

	// A full-day block ends at local midnight of the next day.
	whole := validBlockInput()
	whole.LocalDate, whole.StartMinute, whole.EndMinute = "2026-12-03", 0, 1440
	block, _, err = service.CreateBlock(context.Background(), actor, whole)
	if err != nil || block.EndsAt.Format(time.RFC3339) != "2026-12-03T17:00:00Z" {
		t.Fatalf("whole day=%v err=%v", block.EndsAt, err)
	}
}

func TestListAndReleaseUseTheActorScope(t *testing.T) {
	repository := &blockRepositoryStub{current: model.CourtBlock{ID: "block", VenueID: "venue", OrganizationID: "org"}}
	service := blockDomain.NewService(repository, directoryStub{}, func() string { return "id" })
	staff := actorWith("venue_staff", "venue", "org")

	if _, err := service.ListBlocks(context.Background(), staff, "venue", "2026-12-02"); err != nil || repository.listOrg != "org" {
		t.Fatalf("list err=%v org=%q", err, repository.listOrg)
	}
	if _, err := service.ListBlocks(context.Background(), staff, "other", "2026-12-02"); !errors.Is(err, bookingException.ErrForbidden) {
		t.Fatalf("other venue err=%v", err)
	}
	if _, err := service.ListBlocks(context.Background(), staff, "venue", "tomorrow"); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("bad date err=%v", err)
	}
	if _, err := service.ReleaseBlock(context.Background(), actorWith("tenant_owner", "venue", "other-org"), "block"); !errors.Is(err, bookingException.ErrNotFound) || repository.released != 0 {
		t.Fatalf("foreign release err=%v", err)
	}
	if _, err := service.ReleaseBlock(context.Background(), staff, "block"); err != nil || repository.released != 1 {
		t.Fatalf("release err=%v", err)
	}
}
