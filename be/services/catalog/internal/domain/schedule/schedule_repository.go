package schedule

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type ReplaceOperatingHoursParams struct {
	VenueID         string
	OrganizationID  string
	ActorID         string
	ExpectedVersion int32
	Days            []model.OperatingDay
}

type CreateScheduleExceptionParams struct {
	VenueID      string
	ActorID      string
	LocalDate    string
	IsClosed     bool
	OpensMinute  int32
	ClosesMinute int32
	Reason       string
}

type ScheduleRepository interface {
	// UpsertVenueProjection reports whether the event was newer than the stored copy.
	UpsertVenueProjection(ctx context.Context, venue model.VenueProjection) (bool, error)
	// GetVenueSchedule returns ErrVenueNotSynced when the projection is missing.
	// Exceptions are limited to dates on or after fromDate; an empty fromDate
	// loads no exceptions.
	GetVenueSchedule(ctx context.Context, venueID, fromDate string) (model.VenueSchedule, error)
	// ReplaceOperatingHours returns ErrVersionConflict when ExpectedVersion is stale.
	ReplaceOperatingHours(ctx context.Context, params ReplaceOperatingHoursParams) error
	CreateScheduleException(ctx context.Context, params CreateScheduleExceptionParams) (model.ScheduleException, error)
	GetScheduleException(ctx context.Context, exceptionID string) (model.ScheduleException, error)
	DeleteScheduleException(ctx context.Context, exceptionID, venueID string) error
}
