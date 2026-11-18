package test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

var ho = func() *time.Location { location, _ := time.LoadLocation("Asia/Ho_Chi_Minh"); return location }()

// catalogStub prices every 15 minutes at 100,000 VND per hour in Asia/Ho_Chi_Minh.
type catalogStub struct {
	placement model.CourtPlacement
	quoteErr  error
	slots     []model.VenueSlots
	slotCalls int
}

func (c *catalogStub) GetCourtPlacement(context.Context, string) (model.CourtPlacement, error) {
	return c.placement, nil
}

func (c *catalogStub) QuotePrice(_ context.Context, courtID, localDate string, start, end int32) (model.PriceQuote, error) {
	if c.quoteErr != nil {
		return model.PriceQuote{}, c.quoteErr
	}
	date, _ := time.ParseInLocation("2006-01-02", localDate, ho)
	total := int64(end-start) * 100_000 / 60
	return model.PriceQuote{
		CourtID: courtID, VenueID: c.placement.VenueID, OrganizationID: c.placement.OrganizationID, Timezone: "Asia/Ho_Chi_Minh",
		LocalDate: localDate, StartMinute: start, EndMinute: end,
		StartsAt: date.Add(time.Duration(start) * time.Minute), EndsAt: date.Add(time.Duration(end) * time.Minute),
		TotalVND: total, Lines: []model.PriceLine{{RuleID: "rule", StartMinute: start, EndMinute: end, PricePerHourVND: 100_000, AmountVND: total}}, PricingVersion: 4,
	}, nil
}

func (c *catalogStub) ListPricedSlots(context.Context, []string, string, int32, int32, int32) ([]model.VenueSlots, error) {
	c.slotCalls++
	result := make([]model.VenueSlots, len(c.slots))
	for index, venue := range c.slots {
		result[index] = venue
		result[index].Slots = append([]model.PricedSlot(nil), venue.Slots...)
	}
	return result, nil
}

// commissionStub charges 10% plus 1,000 VND on every venue.
type commissionStub struct {
	err   error
	calls []string
}

func (c *commissionStub) Resolve(_ context.Context, organizationID, venueID string) (model.CommissionRule, error) {
	c.calls = append(c.calls, organizationID+"/"+venueID)
	if c.err != nil {
		return model.CommissionRule{}, c.err
	}
	return model.CommissionRule{ID: "rule-venue", Scope: "VENUE", VenueID: venueID, RateBPS: 1000, FixedFeeVND: 1000, Version: 3}, nil
}

type bookingRepositoryStub struct {
	created     []bookingDomain.CreateHoldParams
	createErr   error
	stored      model.Booking
	occupancies []model.Occupancy
	listAfter   *bookingDomain.Cursor
	listItems   []model.Booking
	change      *bookingDomain.StatusChange
}

func (r *bookingRepositoryStub) CreateHold(_ context.Context, params bookingDomain.CreateHoldParams) (model.Booking, bool, error) {
	r.created = append(r.created, params)
	return params.Booking, false, r.createErr
}
func (r *bookingRepositoryStub) GetBooking(context.Context, string) (model.Booking, error) {
	return r.stored, nil
}
func (r *bookingRepositoryStub) ListCustomerBookings(_ context.Context, _ string, after *bookingDomain.Cursor, limit int32) ([]model.Booking, error) {
	r.listAfter = after
	if int(limit) < len(r.listItems) {
		return r.listItems[:limit], nil
	}
	return r.listItems, nil
}
func (r *bookingRepositoryStub) ExpireOverdueHolds(context.Context, int32) (int, bool, error) {
	return 0, false, nil
}
func (r *bookingRepositoryStub) ListActiveOccupancies(context.Context, []string, time.Time, time.Time) ([]model.Occupancy, error) {
	return r.occupancies, nil
}
func (r *bookingRepositoryStub) TransitionBooking(_ context.Context, _ string, decide func(model.Booking) (*bookingDomain.StatusChange, error)) (model.Booking, error) {
	change, err := decide(r.stored)
	r.change = change
	if err != nil || change == nil {
		return r.stored, err
	}
	r.stored.Status, r.stored.HoldExpiresAt = change.To, change.HoldExpiresAt
	return r.stored, nil
}

var bookingNow = time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC) // 09:00 Asia/Ho_Chi_Minh

func publishedPlacement() model.CourtPlacement {
	return model.CourtPlacement{CourtID: "court", VenueID: "venue", OrganizationID: "org", CourtStatus: "ACTIVE", SlotIntervalMinutes: 30, Timezone: "Asia/Ho_Chi_Minh", VenueStatus: "PUBLISHED"}
}

func holdInput() bookingDomain.CreateHoldInput {
	return bookingDomain.CreateHoldInput{CourtID: "court", LocalDate: "2026-12-02", StartMinute: 600, EndMinute: 690, IdempotencyKey: "hold-key-0001"}
}

func TestBookingStateMachine(t *testing.T) {
	statuses := []string{"PENDING_PAYMENT", "PAYMENT_REVIEW", "CONFIRMED", "PAYMENT_FAILED", "EXPIRED", "CHECKED_IN", "COMPLETED", "CANCELLED"}
	allowed := map[[2]string]bool{
		{"PENDING_PAYMENT", "CONFIRMED"}: true, {"PENDING_PAYMENT", "PAYMENT_FAILED"}: true, {"PENDING_PAYMENT", "EXPIRED"}: true,
		{"PENDING_PAYMENT", "PAYMENT_REVIEW"}: true, {"PAYMENT_REVIEW", "CONFIRMED"}: true, {"PAYMENT_REVIEW", "PAYMENT_FAILED"}: true,
		{"PAYMENT_REVIEW", "EXPIRED"}: true,
		{"CONFIRMED", "CHECKED_IN"}:   true, {"CONFIRMED", "CANCELLED"}: true, {"CHECKED_IN", "COMPLETED"}: true,
	}
	for _, from := range statuses {
		for _, to := range statuses {
			if got := bookingDomain.CanTransition(from, to); got != allowed[[2]string{from, to}] {
				t.Fatalf("%s -> %s = %v", from, to, got)
			}
		}
	}
	for _, status := range []string{"PAYMENT_FAILED", "EXPIRED", "COMPLETED", "CANCELLED"} {
		if !bookingDomain.IsTerminal(status) {
			t.Fatalf("%s should be terminal", status)
		}
	}
	if bookingDomain.IsTerminal("CONFIRMED") || !bookingDomain.ReleasesCourt("EXPIRED") || bookingDomain.ReleasesCourt("COMPLETED") {
		t.Fatal("terminal/release classification")
	}
}

func TestCreateHoldValidationAndSnapshot(t *testing.T) {
	customer := model.Actor{ID: "customer"}
	tests := []struct {
		name      string
		actor     model.Actor
		placement func(*model.CourtPlacement)
		quoteErr  error
		repoErr   error
		change    func(*bookingDomain.CreateHoldInput)
		want      error
	}{
		{name: "valid hold", actor: customer},
		{name: "admin cannot hold", actor: model.Actor{ID: "admin", IsAdmin: true}, want: bookingException.ErrForbidden},
		{name: "anonymous", want: bookingException.ErrForbidden},
		{name: "draft venue", actor: customer, placement: func(p *model.CourtPlacement) { p.VenueStatus = "DRAFT" }, want: bookingException.ErrNotFound},
		{name: "inactive court", actor: customer, placement: func(p *model.CourtPlacement) { p.CourtStatus = "INACTIVE" }, want: bookingException.ErrNotFound},
		{name: "price missing", actor: customer, quoteErr: bookingException.ErrPriceNotConfigured, want: bookingException.ErrPriceNotConfigured},
		{name: "outside hours", actor: customer, quoteErr: bookingException.ErrOutsideOperatingHours, want: bookingException.ErrOutsideOperatingHours},
		{name: "start in the past", actor: customer, change: func(i *bookingDomain.CreateHoldInput) { i.StartMinute, i.EndMinute = 480, 540 }, want: bookingException.ErrInvalidInput},
		{name: "misaligned minutes", actor: customer, change: func(i *bookingDomain.CreateHoldInput) { i.EndMinute = 680 }, want: bookingException.ErrInvalidInput},
		{name: "bad date", actor: customer, change: func(i *bookingDomain.CreateHoldInput) { i.LocalDate = "2026/12/02" }, want: bookingException.ErrInvalidInput},
		{name: "short key", actor: customer, change: func(i *bookingDomain.CreateHoldInput) { i.IdempotencyKey = "short" }, want: bookingException.ErrInvalidInput},
		{name: "overlap hides other customers", actor: customer, repoErr: bookingException.ErrCourtTimeUnavailable, want: bookingException.ErrBookingSlotUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			placement := publishedPlacement()
			if test.placement != nil {
				test.placement(&placement)
			}
			repository := &bookingRepositoryStub{createErr: test.repoErr}
			service := bookingDomain.NewService(repository, &catalogStub{placement: placement, quoteErr: test.quoteErr}, &commissionStub{}, 5*time.Minute, func() string { return "booking-id" }).
				WithClock(func() time.Time { return bookingNow })
			input := holdInput()
			if test.change != nil {
				test.change(&input)
			}
			booking, _, err := service.CreateHold(context.Background(), test.actor, input)
			if !errors.Is(err, test.want) {
				t.Fatalf("err=%v want %v", err, test.want)
			}
			if test.want != nil {
				return
			}
			params := repository.created[0]
			if booking.Status != "PENDING_PAYMENT" || booking.CustomerID != "customer" || booking.TotalAmountVND != 150_000 ||
				!booking.HoldExpiresAt.Equal(bookingNow.Add(5*time.Minute)) || booking.CancellationPolicyCode != "DEFAULT_V1" ||
				booking.StartsAt.Format(time.RFC3339) != "2026-12-02T03:00:00Z" || string(params.PricingSnapshot) == "" || params.RequestHash == "" {
				t.Fatalf("booking=%+v params=%+v", booking, params)
			}
			// 10% of 150,000 + 1,000 flat, snapshotted with the rule version.
			stored := params.Booking
			if stored.PlatformFeeVND != 16_000 || stored.VenueReceivableVND != 134_000 || stored.Commission == nil ||
				stored.Commission.RuleID != "rule-venue" || stored.Commission.Version != 3 || stored.Commission.RateBPS != 1000 {
				t.Fatalf("commission=%+v fee=%d receivable=%d", stored.Commission, stored.PlatformFeeVND, stored.VenueReceivableVND)
			}
		})
	}
}

func TestAvailabilityRemovesOccupiedAndPastSlots(t *testing.T) {
	date, _ := time.ParseInLocation("2006-01-02", "2026-12-02", ho)
	slot := func(court string, start int32) model.PricedSlot {
		return model.PricedSlot{CourtID: court, StartMinute: start, EndMinute: start + 60, StartsAt: date.Add(time.Duration(start) * time.Minute), EndsAt: date.Add(time.Duration(start+60) * time.Minute), TotalVND: int64(start) * 100}
	}
	catalog := &catalogStub{slots: []model.VenueSlots{{VenueID: "venue", Timezone: "Asia/Ho_Chi_Minh", LocalDate: "2026-12-02", Slots: []model.PricedSlot{
		slot("a", 480), // 08:00 is before "now" (09:00)
		slot("a", 600), // occupied 10:00-11:00 on court a
		slot("a", 660), // touches the occupancy end, stays free
		slot("b", 600), // other court, free
	}}}}
	repository := &bookingRepositoryStub{occupancies: []model.Occupancy{{VenueID: "venue", CourtID: "a", StartsAt: date.Add(600 * time.Minute), EndsAt: date.Add(660 * time.Minute)}}}
	service := bookingDomain.NewService(repository, catalog, &commissionStub{}, 0, nil).WithClock(func() time.Time { return bookingNow })

	result, err := service.GetAvailability(context.Background(), "venue", "2026-12-02", 60)
	if err != nil || len(result.Slots) != 2 || result.Slots[0].StartMinute != 660 || result.Slots[1].CourtID != "b" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	summary, err := service.SearchAvailability(context.Background(), []string{"venue"}, "2026-12-02", 0, 0, 60)
	if err != nil || len(summary) != 1 || summary[0].AvailableSlots != 2 || summary[0].MinPriceVND != 60_000 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	if empty, err := service.SearchAvailability(context.Background(), nil, "2026-12-02", 0, 0, 0); err != nil || len(empty) != 0 {
		t.Fatalf("empty search=%+v err=%v", empty, err)
	}
	if _, err := service.GetAvailability(context.Background(), "venue", "02-12-2026", 0); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("bad date err=%v", err)
	}
	catalog.slots = nil
	if _, err := service.GetAvailability(context.Background(), "hidden", "2026-12-02", 0); !errors.Is(err, bookingException.ErrNotFound) {
		t.Fatalf("unpublished venue err=%v", err)
	}
}

func TestListMyBookingsPagesWithCursor(t *testing.T) {
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	items := []model.Booking{{ID: "3", CreatedAt: created.Add(3 * time.Second)}, {ID: "2", CreatedAt: created.Add(2 * time.Second)}, {ID: "1", CreatedAt: created.Add(time.Second)}}
	repository := &bookingRepositoryStub{listItems: items}
	service := bookingDomain.NewService(repository, &catalogStub{}, &commissionStub{}, 0, nil)
	actor := model.Actor{ID: "customer"}

	page, next, err := service.ListMyBookings(context.Background(), actor, 2, "")
	if err != nil || len(page) != 2 || next == "" {
		t.Fatalf("page=%d next=%q err=%v", len(page), next, err)
	}
	if _, _, err := service.ListMyBookings(context.Background(), actor, 2, next); err != nil || repository.listAfter == nil || repository.listAfter.ID != "2" || !repository.listAfter.CreatedAt.Equal(items[1].CreatedAt) {
		t.Fatalf("cursor=%+v err=%v", repository.listAfter, err)
	}
	if _, _, err := service.ListMyBookings(context.Background(), actor, 2, "not-a-cursor!"); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("bad cursor err=%v", err)
	}
	if _, _, err := service.ListMyBookings(context.Background(), actor, constant.BookingListMaxLimit+1, ""); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("limit err=%v", err)
	}
	repository.stored = model.Booking{ID: "x", CustomerID: "someone-else"}
	if _, err := service.GetMyBooking(context.Background(), actor, "x"); !errors.Is(err, bookingException.ErrNotFound) {
		t.Fatalf("foreign booking err=%v", err)
	}
}
