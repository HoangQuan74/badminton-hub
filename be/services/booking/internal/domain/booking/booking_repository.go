package booking

import (
	"context"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

type CreateHoldParams struct {
	Booking         model.Booking
	PricingSnapshot []byte
	ActorID         string
	IdempotencyKey  string
	RequestHash     string
}

// Cursor is the keyset position of the last row of a page.
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

type BookingRepository interface {
	// CreateHold expires overdue holds on the court, then stores the occupancy,
	// booking and creation transition atomically under the court lock. A
	// repeated key replays the first booking; an overlap returns
	// ErrCourtTimeUnavailable.
	CreateHold(ctx context.Context, params CreateHoldParams) (model.Booking, bool, error)
	GetBooking(ctx context.Context, bookingID string) (model.Booking, error)
	ListCustomerBookings(ctx context.Context, customerID string, after *Cursor, limit int32) ([]model.Booking, error)
	// ExpireOverdueHolds expires up to limit holds; skipped is true when another
	// runner holds the job lock.
	ExpireOverdueHolds(ctx context.Context, limit int32) (expired int, skipped bool, err error)
	// ListActiveOccupancies ignores holds whose expiry has passed.
	ListActiveOccupancies(ctx context.Context, venueIDs []string, from, to time.Time) ([]model.Occupancy, error)
	// TransitionBooking locks the booking row, asks decide for a change (nil
	// means nothing to do) and applies it with its audit row, the court release
	// and the outbox event in one transaction. It returns the current booking.
	TransitionBooking(ctx context.Context, bookingID string, decide func(model.Booking) (*StatusChange, error)) (model.Booking, error)
}

// StatusChange is one validated state-machine step.
type StatusChange struct {
	To            string
	HoldExpiresAt *time.Time
	ActorType     string
	ActorID       string
	Reason        string
	ReleaseCourt  bool
	Event         *model.OutboxEvent
}

// CatalogPricing reads court ownership, quotes and priced slots from Catalog.
type CatalogPricing interface {
	GetCourtPlacement(ctx context.Context, courtID string) (model.CourtPlacement, error)
	QuotePrice(ctx context.Context, courtID, localDate string, startMinute, endMinute int32) (model.PriceQuote, error)
	ListPricedSlots(ctx context.Context, venueIDs []string, localDate string, durationMinutes, fromMinute, toMinute int32) ([]model.VenueSlots, error)
}

// CommissionResolver returns the commission rule that applies to a venue.
type CommissionResolver interface {
	Resolve(ctx context.Context, organizationID, venueID string) (model.CommissionRule, error)
}
