package schedule

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/access"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type Service struct {
	repository ScheduleRepository
	now        func() time.Time
}

func NewService(repository ScheduleRepository) *Service {
	return &Service{repository: repository, now: time.Now}
}

// WithClock replaces the clock in tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// ApplyVenueProjection stores an Identity venue event; stale or duplicate versions are ignored.
func (s *Service) ApplyVenueProjection(ctx context.Context, venue model.VenueProjection) (bool, error) {
	if strings.TrimSpace(venue.VenueID) == "" || strings.TrimSpace(venue.OrganizationID) == "" ||
		strings.TrimSpace(venue.Status) == "" || venue.Version <= 0 {
		return false, catalogException.ErrInvalidInput
	}
	if _, err := LoadLocation(venue.Timezone); err != nil {
		return false, err
	}
	return s.repository.UpsertVenueProjection(ctx, venue)
}

func (s *Service) GetTenantSchedule(ctx context.Context, actor model.Actor, venueID string) (model.VenueSchedule, error) {
	if _, err := s.requireVenueSchedule(ctx, actor, venueID, false); err != nil {
		return model.VenueSchedule{}, err
	}
	return s.currentSchedule(ctx, venueID)
}

func (s *Service) GetPublicSchedule(ctx context.Context, venueID string) (model.VenueSchedule, error) {
	if strings.TrimSpace(venueID) == "" {
		return model.VenueSchedule{}, catalogException.ErrInvalidInput
	}
	schedule, err := s.currentSchedule(ctx, venueID)
	if errors.Is(err, catalogException.ErrVenueNotSynced) {
		return model.VenueSchedule{}, catalogException.ErrNotFound
	}
	if err != nil {
		return model.VenueSchedule{}, err
	}
	if schedule.VenueStatus != constant.VenueStatusPublished {
		return model.VenueSchedule{}, catalogException.ErrNotFound
	}
	return schedule, nil
}

func (s *Service) ReplaceOperatingHours(ctx context.Context, actor model.Actor, venueID string, expectedVersion int32, days []model.OperatingDay) (model.VenueSchedule, error) {
	normalized, err := NormalizeOperatingDays(days)
	if err != nil {
		return model.VenueSchedule{}, err
	}
	if expectedVersion < 0 {
		return model.VenueSchedule{}, catalogException.ErrInvalidInput
	}
	current, err := s.requireVenueSchedule(ctx, actor, venueID, true)
	if err != nil {
		return model.VenueSchedule{}, err
	}
	if err := s.repository.ReplaceOperatingHours(ctx, ReplaceOperatingHoursParams{
		VenueID:         current.VenueID,
		OrganizationID:  current.OrganizationID,
		ActorID:         actor.ID,
		ExpectedVersion: expectedVersion,
		Days:            normalized,
	}); err != nil {
		return model.VenueSchedule{}, err
	}
	return s.currentSchedule(ctx, venueID)
}

type CreateExceptionInput struct {
	LocalDate    string
	IsClosed     bool
	OpensMinute  int32
	ClosesMinute int32
	Reason       string
}

func (s *Service) CreateScheduleException(ctx context.Context, actor model.Actor, venueID string, input CreateExceptionInput) (model.ScheduleException, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	if utf8.RuneCountInString(input.Reason) > constant.ScheduleExceptionReasonMaxRunes {
		return model.ScheduleException{}, catalogException.ErrInvalidInput
	}
	if input.IsClosed {
		input.OpensMinute, input.ClosesMinute = 0, 0
	} else if !ValidMinuteRange(input.OpensMinute, input.ClosesMinute) {
		return model.ScheduleException{}, catalogException.ErrInvalidOperatingHours
	}

	current, err := s.requireVenueSchedule(ctx, actor, venueID, true)
	if err != nil {
		return model.ScheduleException{}, err
	}
	location, err := LoadLocation(current.Timezone)
	if err != nil {
		return model.ScheduleException{}, err
	}
	date, err := ParseLocalDate(input.LocalDate, location)
	if err != nil {
		return model.ScheduleException{}, err
	}
	if date.Before(s.today(location)) {
		return model.ScheduleException{}, catalogException.ErrInvalidInput
	}

	return s.repository.CreateScheduleException(ctx, CreateScheduleExceptionParams{
		VenueID:      current.VenueID,
		ActorID:      actor.ID,
		LocalDate:    FormatLocalDate(date),
		IsClosed:     input.IsClosed,
		OpensMinute:  input.OpensMinute,
		ClosesMinute: input.ClosesMinute,
		Reason:       input.Reason,
	})
}

func (s *Service) DeleteScheduleException(ctx context.Context, actor model.Actor, exceptionID string) error {
	if strings.TrimSpace(actor.ID) == "" {
		return catalogException.ErrForbidden
	}
	if strings.TrimSpace(exceptionID) == "" {
		return catalogException.ErrInvalidInput
	}
	exception, err := s.repository.GetScheduleException(ctx, exceptionID)
	if err != nil {
		return err
	}
	// Hide exceptions of other tenants behind not-found.
	if _, err := s.requireVenueSchedule(ctx, actor, exception.VenueID, true); errors.Is(err, catalogException.ErrForbidden) {
		return catalogException.ErrNotFound
	} else if err != nil {
		return err
	}
	return s.repository.DeleteScheduleException(ctx, exception.ID, exception.VenueID)
}

// requireVenueSchedule authorizes the actor and checks that the snapshot
// scope and the Identity projection agree on the tenant.
func (s *Service) requireVenueSchedule(ctx context.Context, actor model.Actor, venueID string, requireOwner bool) (model.VenueSchedule, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.VenueSchedule{}, catalogException.ErrForbidden
	}
	if strings.TrimSpace(venueID) == "" {
		return model.VenueSchedule{}, catalogException.ErrInvalidInput
	}
	scope, err := access.RequireVenue(actor, venueID, requireOwner)
	if err != nil {
		return model.VenueSchedule{}, err
	}
	current, err := s.repository.GetVenueSchedule(ctx, venueID, "")
	if err != nil {
		return model.VenueSchedule{}, err
	}
	if current.OrganizationID != scope.OrganizationID {
		return model.VenueSchedule{}, catalogException.ErrForbidden
	}
	if current.VenueStatus == constant.VenueStatusArchived {
		return model.VenueSchedule{}, catalogException.ErrNotFound
	}
	return current, nil
}

// currentSchedule loads exceptions from today (venue-local) onwards.
func (s *Service) currentSchedule(ctx context.Context, venueID string) (model.VenueSchedule, error) {
	base, err := s.repository.GetVenueSchedule(ctx, venueID, "")
	if err != nil {
		return model.VenueSchedule{}, err
	}
	location, err := LoadLocation(base.Timezone)
	if err != nil {
		return model.VenueSchedule{}, err
	}
	return s.repository.GetVenueSchedule(ctx, venueID, FormatLocalDate(s.today(location)))
}

func (s *Service) today(location *time.Location) time.Time {
	now := s.now().In(location)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
}
