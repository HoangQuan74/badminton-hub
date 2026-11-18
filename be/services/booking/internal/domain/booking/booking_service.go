package booking

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

const localDateLayout = "2006-01-02"

type Service struct {
	repository BookingRepository
	catalog    CatalogPricing
	commission CommissionResolver
	holdTTL    time.Duration
	now        func() time.Time
	newID      func() string
}

func NewService(repository BookingRepository, catalog CatalogPricing, commission CommissionResolver, holdTTL time.Duration, newID func() string) *Service {
	if holdTTL <= 0 {
		holdTTL = constant.DefaultHoldTTL
	}
	return &Service{repository: repository, catalog: catalog, commission: commission, holdTTL: holdTTL, now: time.Now, newID: newID}
}

// WithClock replaces the clock in tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

type CreateHoldInput struct {
	CourtID        string
	LocalDate      string
	StartMinute    int32
	EndMinute      int32
	IdempotencyKey string
}

// CreateHold reserves a court for the customer until the hold expires. The
// price comes from Catalog and, with the commission rule that applies to the
// venue, is snapshotted; the overlap decision belongs to the database
// constraint.
func (s *Service) CreateHold(ctx context.Context, actor model.Actor, input CreateHoldInput) (model.Booking, bool, error) {
	if strings.TrimSpace(actor.ID) == "" || actor.IsAdmin {
		return model.Booking{}, false, bookingException.ErrForbidden
	}
	input.CourtID = strings.TrimSpace(input.CourtID)
	input.LocalDate = strings.TrimSpace(input.LocalDate)
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)
	if input.CourtID == "" || len(input.IdempotencyKey) < constant.IdempotencyKeyMinLength || len(input.IdempotencyKey) > constant.IdempotencyKeyMaxLength ||
		!validMinuteRange(input.StartMinute, input.EndMinute) {
		return model.Booking{}, false, bookingException.ErrInvalidInput
	}
	if _, err := time.Parse(localDateLayout, input.LocalDate); err != nil {
		return model.Booking{}, false, bookingException.ErrInvalidInput
	}

	placement, err := s.catalog.GetCourtPlacement(ctx, input.CourtID)
	if err != nil {
		return model.Booking{}, false, err
	}
	if placement.CourtStatus != constant.CourtStatusActive || placement.VenueStatus != constant.VenueStatusPublished {
		return model.Booking{}, false, bookingException.ErrNotFound
	}
	quote, err := s.catalog.QuotePrice(ctx, input.CourtID, input.LocalDate, input.StartMinute, input.EndMinute)
	if err != nil {
		return model.Booking{}, false, err
	}
	if quote.VenueID != placement.VenueID || quote.OrganizationID != placement.OrganizationID {
		return model.Booking{}, false, bookingException.ErrDependencyUnavailable
	}
	now := s.now()
	if !quote.StartsAt.After(now) {
		return model.Booking{}, false, bookingException.ErrInvalidInput
	}

	snapshot, err := json.Marshal(model.PricingSnapshot{PricingVersion: quote.PricingVersion, TotalVND: quote.TotalVND, Lines: quote.Lines})
	if err != nil {
		return model.Booking{}, false, err
	}
	rule, err := s.commission.Resolve(ctx, quote.OrganizationID, quote.VenueID)
	if err != nil {
		// The PLATFORM rule always exists; missing it is a broken deployment.
		return model.Booking{}, false, fmt.Errorf("resolve commission: %w", err)
	}
	platformFee, venueReceivable := rule.Fee(quote.TotalVND)
	commission := rule.Snapshot()
	expiresAt := now.Add(s.holdTTL).UTC()
	created, replayed, err := s.repository.CreateHold(ctx, CreateHoldParams{
		Booking: model.Booking{
			ID:                     s.newID(),
			CourtID:                quote.CourtID,
			VenueID:                quote.VenueID,
			OrganizationID:         quote.OrganizationID,
			CustomerID:             actor.ID,
			Source:                 constant.BookingSourceOnline,
			Status:                 constant.BookingStatusPendingPayment,
			Timezone:               quote.Timezone,
			LocalDate:              quote.LocalDate,
			StartMinute:            quote.StartMinute,
			EndMinute:              quote.EndMinute,
			StartsAt:               quote.StartsAt.UTC(),
			EndsAt:                 quote.EndsAt.UTC(),
			HoldExpiresAt:          &expiresAt,
			TotalAmountVND:         quote.TotalVND,
			PriceLines:             quote.Lines,
			CancellationPolicyCode: constant.CancellationPolicyDefault,
			PlatformFeeVND:         platformFee,
			VenueReceivableVND:     venueReceivable,
			Commission:             &commission,
		},
		PricingSnapshot: snapshot,
		ActorID:         actor.ID,
		IdempotencyKey:  input.IdempotencyKey,
		RequestHash:     holdRequestHash(input),
	})
	// Customers learn only that the slot is taken, not who holds it.
	if errors.Is(err, bookingException.ErrCourtTimeUnavailable) {
		return model.Booking{}, false, bookingException.ErrBookingSlotUnavailable
	}
	return created, replayed, err
}

// GetMyBooking hides bookings of other customers behind not-found.
func (s *Service) GetMyBooking(ctx context.Context, actor model.Actor, bookingID string) (model.Booking, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.Booking{}, bookingException.ErrForbidden
	}
	current, err := s.repository.GetBooking(ctx, strings.TrimSpace(bookingID))
	if err != nil {
		return model.Booking{}, err
	}
	if current.CustomerID != actor.ID {
		return model.Booking{}, bookingException.ErrNotFound
	}
	return current, nil
}

func (s *Service) ListMyBookings(ctx context.Context, actor model.Actor, limit int32, cursor string) ([]model.Booking, string, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return nil, "", bookingException.ErrForbidden
	}
	if limit <= 0 {
		limit = constant.BookingListDefaultLimit
	}
	if limit > constant.BookingListMaxLimit {
		return nil, "", bookingException.ErrInvalidInput
	}
	after, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	items, err := s.repository.ListCustomerBookings(ctx, actor.ID, after, limit+1)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > int(limit) {
		items = items[:limit]
		last := items[len(items)-1]
		next = encodeCursor(Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return items, next, nil
}

type Availability struct {
	VenueID   string
	Timezone  string
	LocalDate string
	Slots     []model.PricedSlot
}

// GetAvailability returns priced slots that are open, in the future and free.
func (s *Service) GetAvailability(ctx context.Context, venueID, localDate string, durationMinutes int32) (Availability, error) {
	venueID = strings.TrimSpace(venueID)
	if venueID == "" {
		return Availability{}, bookingException.ErrInvalidInput
	}
	venues, err := s.freeSlots(ctx, []string{venueID}, localDate, durationMinutes, 0, 0)
	if err != nil {
		return Availability{}, err
	}
	if len(venues) == 0 {
		return Availability{}, bookingException.ErrNotFound
	}
	return Availability{VenueID: venues[0].VenueID, Timezone: venues[0].Timezone, LocalDate: venues[0].LocalDate, Slots: venues[0].Slots}, nil
}

// SearchAvailability summarizes free slots per venue for search results.
func (s *Service) SearchAvailability(ctx context.Context, venueIDs []string, localDate string, fromMinute, toMinute, durationMinutes int32) ([]model.VenueAvailability, error) {
	if len(venueIDs) == 0 {
		return []model.VenueAvailability{}, nil
	}
	if len(venueIDs) > constant.SearchMaxVenues {
		return nil, bookingException.ErrInvalidInput
	}
	venues, err := s.freeSlots(ctx, venueIDs, localDate, durationMinutes, fromMinute, toMinute)
	if err != nil {
		return nil, err
	}
	result := make([]model.VenueAvailability, 0, len(venues))
	for _, venue := range venues {
		summary := model.VenueAvailability{VenueID: venue.VenueID}
		for _, slot := range venue.Slots {
			summary.AvailableSlots++
			if summary.MinPriceVND == 0 || slot.TotalVND < summary.MinPriceVND {
				summary.MinPriceVND = slot.TotalVND
			}
		}
		result = append(result, summary)
	}
	return result, nil
}

func (s *Service) freeSlots(ctx context.Context, venueIDs []string, localDate string, durationMinutes, fromMinute, toMinute int32) ([]model.VenueSlots, error) {
	if _, err := time.Parse(localDateLayout, strings.TrimSpace(localDate)); err != nil {
		return nil, bookingException.ErrInvalidInput
	}
	if durationMinutes < 0 || durationMinutes > constant.MinutesPerDay || durationMinutes%constant.MinuteStep != 0 ||
		fromMinute < 0 || toMinute < 0 || fromMinute > constant.MinutesPerDay || toMinute > constant.MinutesPerDay {
		return nil, bookingException.ErrInvalidInput
	}
	venues, err := s.catalog.ListPricedSlots(ctx, venueIDs, strings.TrimSpace(localDate), durationMinutes, fromMinute, toMinute)
	if err != nil {
		return nil, err
	}
	var from, to time.Time
	for _, venue := range venues {
		for _, slot := range venue.Slots {
			if from.IsZero() || slot.StartsAt.Before(from) {
				from = slot.StartsAt
			}
			if slot.EndsAt.After(to) {
				to = slot.EndsAt
			}
		}
	}
	if from.IsZero() {
		return venues, nil
	}
	ids := make([]string, 0, len(venues))
	for _, venue := range venues {
		ids = append(ids, venue.VenueID)
	}
	occupied, err := s.repository.ListActiveOccupancies(ctx, ids, from, to)
	if err != nil {
		return nil, err
	}
	byCourt := map[string][]model.Occupancy{}
	for _, item := range occupied {
		byCourt[item.CourtID] = append(byCourt[item.CourtID], item)
	}
	now := s.now()
	for index := range venues {
		free := make([]model.PricedSlot, 0, len(venues[index].Slots))
		for _, slot := range venues[index].Slots {
			if !slot.StartsAt.After(now) || overlaps(byCourt[slot.CourtID], slot) {
				continue
			}
			free = append(free, slot)
		}
		venues[index].Slots = free
	}
	return venues, nil
}

func overlaps(occupied []model.Occupancy, slot model.PricedSlot) bool {
	for _, item := range occupied {
		if slot.StartsAt.Before(item.EndsAt) && slot.EndsAt.After(item.StartsAt) {
			return true
		}
	}
	return false
}

// ExpireHolds is the Cron job body; it is safe to run concurrently.
func (s *Service) ExpireHolds(ctx context.Context, limit int32) (int, bool, error) {
	if limit <= 0 || limit > 1000 {
		limit = constant.ExpireHoldsDefaultLimit
	}
	return s.repository.ExpireOverdueHolds(ctx, limit)
}

// Payable describes what Payment may charge for a booking.
type Payable struct {
	Booking model.Booking
	Payable bool
}

// GetPayableBooking lets Payment read the snapshotted amount; Payment never
// sends an amount to Booking.
func (s *Service) GetPayableBooking(ctx context.Context, bookingID string) (Payable, error) {
	current, err := s.repository.GetBooking(ctx, strings.TrimSpace(bookingID))
	if err != nil {
		return Payable{}, err
	}
	payable := current.Status == constant.BookingStatusPendingPayment && current.HoldExpiresAt != nil && current.HoldExpiresAt.After(s.now())
	return Payable{Booking: current, Payable: payable}, nil
}

func validMinuteRange(start, end int32) bool {
	return start >= 0 && end <= constant.MinutesPerDay && start < end &&
		start%constant.MinuteStep == 0 && end%constant.MinuteStep == 0
}

func holdRequestHash(input CreateHoldInput) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		input.CourtID, input.LocalDate, strconv.Itoa(int(input.StartMinute)), strconv.Itoa(int(input.EndMinute)),
	}, "\x1f")))
	return hex.EncodeToString(sum[:])
}

func encodeCursor(cursor Cursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(cursor.CreatedAt.UnixNano(), 10) + "|" + cursor.ID))
}

func decodeCursor(value string) (*Cursor, error) {
	if value == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, bookingException.ErrInvalidInput
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return nil, bookingException.ErrInvalidInput
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || parts[1] == "" {
		return nil, bookingException.ErrInvalidInput
	}
	return &Cursor{CreatedAt: time.Unix(0, nanos).UTC(), ID: parts[1]}, nil
}

// SubmitPayment moves a live hold to PAYMENT_REVIEW once the customer sent
// transfer evidence. The court stays held until the venue decides or the
// booking starts. Repeating it while in review changes nothing.
func (s *Service) SubmitPayment(ctx context.Context, bookingID, customerID, paymentID string) (model.Booking, error) {
	customerID, paymentID = strings.TrimSpace(customerID), strings.TrimSpace(paymentID)
	if customerID == "" || paymentID == "" {
		return model.Booking{}, bookingException.ErrInvalidInput
	}
	return s.repository.TransitionBooking(ctx, strings.TrimSpace(bookingID), func(current model.Booking) (*StatusChange, error) {
		if current.CustomerID != customerID {
			return nil, bookingException.ErrNotFound
		}
		now := s.now()
		switch {
		case current.Status == constant.BookingStatusPaymentReview:
			return nil, nil
		case current.Status != constant.BookingStatusPendingPayment, current.HoldExpiresAt == nil,
			!current.HoldExpiresAt.After(now), !current.StartsAt.After(now):
			return nil, bookingException.ErrBookingNotPayable
		}
		deadline := current.StartsAt
		return &StatusChange{
			To: constant.BookingStatusPaymentReview, HoldExpiresAt: &deadline, ActorType: constant.ActorTypeCustomer,
			ActorID: customerID, Reason: constant.TransitionReasonPaymentSubmitted + ":" + paymentID,
		}, nil
	})
}

// PaymentDecision is the venue's verdict on transfer evidence.
type PaymentDecision struct {
	BookingID string
	PaymentID string
	Approved  bool
	ActorID   string
	Note      string
}

// ApplyPaymentDecision confirms a booking in review (with booking.confirmed.v1
// in the outbox) or fails it and frees the court. An already applied decision
// is returned unchanged so Payment can retry safely.
func (s *Service) ApplyPaymentDecision(ctx context.Context, input PaymentDecision) (model.Booking, error) {
	input.PaymentID, input.ActorID = strings.TrimSpace(input.PaymentID), strings.TrimSpace(input.ActorID)
	input.Note = strings.TrimSpace(input.Note)
	if input.PaymentID == "" || input.ActorID == "" || len([]rune(input.Note)) > constant.PaymentNoteMaxLength {
		return model.Booking{}, bookingException.ErrInvalidInput
	}
	target, reason := constant.BookingStatusConfirmed, constant.TransitionReasonPaymentApproved
	if !input.Approved {
		target, reason = constant.BookingStatusPaymentFailed, constant.TransitionReasonPaymentRejected
	}
	return s.repository.TransitionBooking(ctx, strings.TrimSpace(input.BookingID), func(current model.Booking) (*StatusChange, error) {
		if current.Status == target {
			return nil, nil
		}
		now := s.now()
		if current.Status != constant.BookingStatusPaymentReview || current.HoldExpiresAt == nil || !current.HoldExpiresAt.After(now) {
			return nil, bookingException.ErrBookingNotPayable
		}
		change := &StatusChange{
			To: target, ActorType: constant.ActorTypeStaff, ActorID: input.ActorID,
			Reason: reason + ":" + input.PaymentID, ReleaseCourt: !input.Approved,
		}
		if input.Note != "" {
			change.Reason += " " + input.Note
		}
		if input.Approved {
			event, err := s.confirmedEvent(current, input.PaymentID, now)
			if err != nil {
				return nil, err
			}
			change.Event = &event
		}
		return change, nil
	})
}

func (s *Service) confirmedEvent(current model.Booking, paymentID string, now time.Time) (model.OutboxEvent, error) {
	eventID := s.newID()
	occurred := now.UTC()
	envelope := map[string]any{
		"event_id": eventID, "event_type": constant.EventBookingConfirmed, "occurred_at": occurred.Format(time.RFC3339Nano),
		"organization_id": current.OrganizationID, "aggregate_id": current.ID, "correlation_id": paymentID,
		"payload": map[string]any{
			"booking_id": current.ID, "organization_id": current.OrganizationID, "venue_id": current.VenueID,
			"court_id": current.CourtID, "customer_id": current.CustomerID, "starts_at": current.StartsAt.UTC().Format(time.RFC3339),
			"ends_at": current.EndsAt.UTC().Format(time.RFC3339), "total_amount_vnd": current.TotalAmountVND, "payment_id": paymentID,
			"platform_fee_vnd": current.PlatformFeeVND, "venue_receivable_vnd": current.VenueReceivableVND,
		},
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return model.OutboxEvent{}, err
	}
	return model.OutboxEvent{
		ID: eventID, EventType: constant.EventBookingConfirmed, Topic: constant.TopicBookingEvents, Key: current.ID,
		AggregateID: current.ID, OrganizationID: current.OrganizationID, Payload: payload, OccurredAt: occurred,
	}, nil
}
