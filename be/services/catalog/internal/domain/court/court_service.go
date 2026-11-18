package court

import (
	"context"
	"errors"
	"strings"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/access"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/validation"
)

type Service struct {
	repository CourtRepository
}

func NewService(repository CourtRepository) *Service {
	return &Service{repository: repository}
}

func (s *Service) ListActiveVenueCourts(ctx context.Context, venueID, organizationID string) ([]model.Court, error) {
	if strings.TrimSpace(venueID) == "" || strings.TrimSpace(organizationID) == "" {
		return nil, catalogException.ErrInvalidInput
	}

	return s.repository.ListCourts(ctx, venueID, organizationID, true)
}

func (s *Service) ListTenantCourts(ctx context.Context, actor model.Actor, venueID string) ([]model.Court, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return nil, catalogException.ErrForbidden
	}

	if strings.TrimSpace(venueID) == "" {
		return nil, catalogException.ErrInvalidInput
	}

	venue, err := access.RequireVenue(actor, venueID, false)
	if err != nil {
		return nil, err
	}

	return s.repository.ListCourts(ctx, venue.VenueID, venue.OrganizationID, false)
}

func (s *Service) GetTenantCourt(ctx context.Context, actor model.Actor, courtID string) (model.Court, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.Court{}, catalogException.ErrForbidden
	}

	if strings.TrimSpace(courtID) == "" {
		return model.Court{}, catalogException.ErrInvalidInput
	}

	current, err := s.authorizeCourt(ctx, actor, courtID, false)
	if errors.Is(err, catalogException.ErrForbidden) {
		return model.Court{}, catalogException.ErrNotFound
	}

	return current, err
}

func (s *Service) CreateCourt(ctx context.Context, actor model.Actor, venueID string, input CreateCourtInput) (model.Court, error) {
	if strings.TrimSpace(actor.ID) == "" || strings.TrimSpace(venueID) == "" {
		return model.Court{}, catalogException.ErrForbidden
	}

	if err := validation.Struct(input); err != nil {
		return model.Court{}, catalogException.ErrInvalidInput
	}

	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > constant.CourtNameMaxBytes {
		return model.Court{}, catalogException.ErrInvalidInput
	}

	if input.SlotIntervalMinutes == 0 {
		input.SlotIntervalMinutes = constant.CourtDefaultSlotIntervalMinutes
	}

	if !validSlotInterval(input.SlotIntervalMinutes) {
		return model.Court{}, catalogException.ErrInvalidInput
	}

	// Only an owner may create courts; persist the authenticated tenant scope.
	venue, err := access.RequireVenue(actor, venueID, true)
	if err != nil {
		return model.Court{}, err
	}

	params := CreateCourtParams{
		OrganizationID:      venue.OrganizationID,
		VenueID:             venue.VenueID,
		Name:                input.Name,
		SlotIntervalMinutes: input.SlotIntervalMinutes,
	}
	return s.repository.CreateCourt(ctx, params)
}

func (s *Service) UpdateCourt(ctx context.Context, actor model.Actor, courtID string, input UpdateCourtInput) (model.Court, error) {
	if strings.TrimSpace(actor.ID) == "" || strings.TrimSpace(courtID) == "" {
		return model.Court{}, catalogException.ErrForbidden
	}

	if err := validation.Struct(input); err != nil {
		return model.Court{}, catalogException.ErrInvalidInput
	}

	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > constant.CourtNameMaxBytes || !validSlotInterval(input.SlotIntervalMinutes) {
		return model.Court{}, catalogException.ErrInvalidInput
	}

	input.Status = strings.ToUpper(strings.TrimSpace(input.Status))
	if input.Status != constant.CourtStatusActive && input.Status != constant.CourtStatusInactive {
		return model.Court{}, catalogException.ErrUnsupportedStatus
	}

	current, err := s.authorizeCourt(ctx, actor, courtID, true)
	if err != nil {
		return model.Court{}, err
	}

	params := UpdateCourtParams{
		Current:             current,
		Name:                input.Name,
		SlotIntervalMinutes: input.SlotIntervalMinutes,
		Status:              input.Status,
	}
	return s.repository.UpdateCourt(ctx, params)
}

func (s *Service) ArchiveCourt(ctx context.Context, actor model.Actor, courtID string) (model.Court, error) {
	if strings.TrimSpace(actor.ID) == "" || strings.TrimSpace(courtID) == "" {
		return model.Court{}, catalogException.ErrForbidden
	}

	current, err := s.authorizeCourt(ctx, actor, courtID, true)
	if err != nil {
		return model.Court{}, err
	}

	return s.repository.ArchiveCourt(ctx, current)
}

func (s *Service) authorizeCourt(ctx context.Context, actor model.Actor, courtID string, requireOwner bool) (model.Court, error) {
	current, err := s.repository.GetCourt(ctx, courtID)
	if err != nil {
		return model.Court{}, err
	}

	venue, err := access.RequireVenue(actor, current.VenueID, requireOwner)
	if err != nil {
		return model.Court{}, err
	}

	// A valid venue membership cannot authorize a court belonging to another tenant.
	if venue.OrganizationID != current.OrganizationID {
		return model.Court{}, catalogException.ErrForbidden
	}

	return current, nil
}

func validSlotInterval(minutes int32) bool {
	return minutes >= constant.CourtMinSlotIntervalMinutes &&
		minutes <= constant.CourtMaxSlotIntervalMinutes &&
		minutes%constant.CourtSlotIntervalStepMinutes == 0
}
