package pricing

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

const maxSlotVenues = 50

type SlotQuery struct {
	VenueIDs        []string
	LocalDate       string
	DurationMinutes int32
	FromMinute      int32
	ToMinute        int32
}

// ListPricedSlots returns, per published venue, every slot that the schedule
// and pricing allow on the date. Venues that are unsynced, unpublished or
// closed return no slots; unpriced slots are omitted. Occupancy is Booking's.
func (s *Service) ListPricedSlots(ctx context.Context, query SlotQuery) ([]model.VenueSlots, error) {
	if len(query.VenueIDs) == 0 || len(query.VenueIDs) > maxSlotVenues || query.DurationMinutes < 0 ||
		query.DurationMinutes > constant.ScheduleMinutesPerDay || query.DurationMinutes%constant.ScheduleMinuteStep != 0 ||
		query.FromMinute < 0 || query.ToMinute < 0 || query.FromMinute > constant.ScheduleMinutesPerDay || query.ToMinute > constant.ScheduleMinutesPerDay {
		return nil, catalogException.ErrInvalidInput
	}
	result := make([]model.VenueSlots, 0, len(query.VenueIDs))
	for _, venueID := range query.VenueIDs {
		slots, err := s.venueSlots(ctx, strings.TrimSpace(venueID), query)
		if errors.Is(err, catalogException.ErrVenueNotSynced) || errors.Is(err, catalogException.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, slots)
	}
	return result, nil
}

func (s *Service) venueSlots(ctx context.Context, venueID string, query SlotQuery) (model.VenueSlots, error) {
	base, err := s.repository.GetVenueSchedule(ctx, venueID, "")
	if err != nil {
		return model.VenueSlots{}, err
	}
	if base.VenueStatus != constant.VenueStatusPublished {
		return model.VenueSlots{}, catalogException.ErrNotFound
	}
	location, err := schedule.LoadLocation(base.Timezone)
	if err != nil {
		return model.VenueSlots{}, err
	}
	date, err := schedule.ParseLocalDate(query.LocalDate, location)
	if err != nil {
		return model.VenueSlots{}, err
	}
	current, err := s.repository.GetVenueSchedule(ctx, venueID, schedule.FormatLocalDate(date))
	if err != nil {
		return model.VenueSlots{}, err
	}
	result := model.VenueSlots{VenueID: venueID, Timezone: current.Timezone, LocalDate: schedule.FormatLocalDate(date), Slots: []model.PricedSlot{}}
	opens, closes, open := schedule.HoursForDate(current, date)
	if !open {
		return result, nil
	}
	courts, err := s.courts.ListCourts(ctx, venueID, current.OrganizationID, true)
	if err != nil {
		return model.VenueSlots{}, err
	}
	rules, err := s.repository.ListPricingRules(ctx, venueID)
	if err != nil {
		return model.VenueSlots{}, err
	}
	windowEnd := closes
	if query.ToMinute > 0 && query.ToMinute < windowEnd {
		windowEnd = query.ToMinute
	}
	dayType := schedule.DayType(date)
	for _, court := range courts {
		result.Slots = append(result.Slots, courtSlots(court, rules, dayType, date, opens, windowEnd, query)...)
	}
	return result, nil
}

func courtSlots(court model.Court, rules []model.PricingRule, dayType string, date time.Time, opens, windowEnd int32, query SlotQuery) []model.PricedSlot {
	interval := court.SlotIntervalMinutes
	if interval <= 0 {
		interval = constant.CourtDefaultSlotIntervalMinutes
	}
	duration := query.DurationMinutes
	if duration == 0 {
		duration = interval
	}
	if duration%interval != 0 {
		return nil
	}
	var slots []model.PricedSlot
	for start := opens; start+duration <= windowEnd; start += interval {
		if start < query.FromMinute {
			continue
		}
		_, total, err := PriceRange(rules, court.ID, dayType, start, start+duration)
		if err != nil {
			continue
		}
		slots = append(slots, model.PricedSlot{
			CourtID:     court.ID,
			CourtName:   court.Name,
			StartMinute: start,
			EndMinute:   start + duration,
			StartsAt:    schedule.LocalInstant(date, start).UTC(),
			EndsAt:      schedule.LocalInstant(date, start+duration).UTC(),
			TotalVND:    total,
		})
	}
	return slots
}
