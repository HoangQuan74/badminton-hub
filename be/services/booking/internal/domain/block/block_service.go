// Package block owns court blocks on the shared court timeline.
package block

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/access"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

const localDateLayout = "2006-01-02"

type Service struct {
	repository BlockRepository
	courts     CourtDirectory
	now        func() time.Time
	newID      func() string
}

func NewService(repository BlockRepository, courts CourtDirectory, newID func() string) *Service {
	return &Service{repository: repository, courts: courts, now: time.Now, newID: newID}
}

// WithClock replaces the clock in tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

type CreateBlockInput struct {
	CourtID        string
	LocalDate      string
	StartMinute    int32
	EndMinute      int32
	Reason         string
	Note           string
	IdempotencyKey string
}

func (s *Service) CreateBlock(ctx context.Context, actor model.Actor, input CreateBlockInput) (model.CourtBlock, bool, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.CourtBlock{}, false, bookingException.ErrForbidden
	}
	input, err := normalizeCreateInput(input)
	if err != nil {
		return model.CourtBlock{}, false, err
	}

	placement, err := s.courts.GetCourtPlacement(ctx, input.CourtID)
	if err != nil {
		return model.CourtBlock{}, false, err
	}
	scope, err := access.RequireVenue(actor, placement.VenueID, false)
	if err != nil || scope.OrganizationID != placement.OrganizationID {
		// Do not reveal courts of other tenants.
		return model.CourtBlock{}, false, bookingException.ErrNotFound
	}
	if placement.CourtStatus != constant.CourtStatusActive || placement.VenueStatus == constant.VenueStatusArchived {
		return model.CourtBlock{}, false, bookingException.ErrNotFound
	}

	location, err := loadLocation(placement.Timezone)
	if err != nil {
		return model.CourtBlock{}, false, bookingException.ErrDependencyUnavailable
	}
	date, err := time.ParseInLocation(localDateLayout, input.LocalDate, location)
	if err != nil {
		return model.CourtBlock{}, false, bookingException.ErrInvalidInput
	}
	startsAt := localInstant(date, input.StartMinute)
	endsAt := localInstant(date, input.EndMinute)
	if !startsAt.After(s.now()) {
		return model.CourtBlock{}, false, bookingException.ErrInvalidInput
	}

	return s.repository.CreateBlock(ctx, CreateBlockParams{
		Block: model.CourtBlock{
			ID:             s.newID(),
			CourtID:        placement.CourtID,
			VenueID:        placement.VenueID,
			OrganizationID: placement.OrganizationID,
			StartsAt:       startsAt.UTC(),
			EndsAt:         endsAt.UTC(),
			LocalDate:      date.Format(localDateLayout),
			StartMinute:    input.StartMinute,
			EndMinute:      input.EndMinute,
			Timezone:       placement.Timezone,
			Reason:         input.Reason,
			Note:           input.Note,
			Active:         true,
			CreatedBy:      actor.ID,
		},
		ActorID:        actor.ID,
		IdempotencyKey: input.IdempotencyKey,
		RequestHash:    requestHash(input),
	})
}

func (s *Service) ListBlocks(ctx context.Context, actor model.Actor, venueID, localDate string) ([]model.CourtBlock, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return nil, bookingException.ErrForbidden
	}
	if strings.TrimSpace(venueID) == "" {
		return nil, bookingException.ErrInvalidInput
	}
	if _, err := time.Parse(localDateLayout, localDate); err != nil {
		return nil, bookingException.ErrInvalidInput
	}
	scope, err := access.RequireVenue(actor, venueID, false)
	if err != nil {
		return nil, err
	}
	return s.repository.ListBlocks(ctx, scope.VenueID, scope.OrganizationID, localDate)
}

func (s *Service) ReleaseBlock(ctx context.Context, actor model.Actor, blockID string) (model.CourtBlock, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.CourtBlock{}, bookingException.ErrForbidden
	}
	if strings.TrimSpace(blockID) == "" {
		return model.CourtBlock{}, bookingException.ErrInvalidInput
	}
	current, err := s.repository.GetBlock(ctx, blockID)
	if err != nil {
		return model.CourtBlock{}, err
	}
	scope, err := access.RequireVenue(actor, current.VenueID, false)
	if err != nil || scope.OrganizationID != current.OrganizationID {
		return model.CourtBlock{}, bookingException.ErrNotFound
	}
	return s.repository.ReleaseBlock(ctx, current.ID, current.OrganizationID, actor.ID)
}

func normalizeCreateInput(input CreateBlockInput) (CreateBlockInput, error) {
	input.CourtID = strings.TrimSpace(input.CourtID)
	input.LocalDate = strings.TrimSpace(input.LocalDate)
	input.Reason = strings.ToUpper(strings.TrimSpace(input.Reason))
	input.Note = strings.TrimSpace(input.Note)
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)

	switch {
	case input.CourtID == "":
		return input, bookingException.ErrInvalidInput
	case len(input.IdempotencyKey) < constant.IdempotencyKeyMinLength || len(input.IdempotencyKey) > constant.IdempotencyKeyMaxLength:
		return input, bookingException.ErrInvalidInput
	case input.Reason != constant.BlockReasonMaintenance && input.Reason != constant.BlockReasonPrivateUse && input.Reason != constant.BlockReasonOther:
		return input, bookingException.ErrInvalidInput
	case utf8.RuneCountInString(input.Note) > constant.BlockNoteMaxRunes:
		return input, bookingException.ErrInvalidInput
	case !validMinuteRange(input.StartMinute, input.EndMinute):
		return input, bookingException.ErrInvalidInput
	}
	return input, nil
}

func validMinuteRange(start, end int32) bool {
	return start >= 0 && end <= constant.MinutesPerDay && start < end &&
		start%constant.MinuteStep == 0 && end%constant.MinuteStep == 0
}

func loadLocation(name string) (*time.Location, error) {
	if strings.TrimSpace(name) == "" || name == "Local" {
		return nil, errors.New("timezone required")
	}
	return time.LoadLocation(name)
}

// localInstant converts a venue-local wall-clock minute; 1440 is next midnight.
func localInstant(date time.Time, minute int32) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), int(minute/60), int(minute%60), 0, 0, date.Location())
}

// requestHash covers only business fields so a retried request matches.
func requestHash(input CreateBlockInput) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		input.CourtID,
		input.LocalDate,
		strconv.Itoa(int(input.StartMinute)),
		strconv.Itoa(int(input.EndMinute)),
		input.Reason,
		input.Note,
	}, "\x1f")))
	return hex.EncodeToString(sum[:])
}
