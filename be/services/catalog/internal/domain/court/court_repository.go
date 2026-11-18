package court

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type CreateCourtParams struct {
	OrganizationID      string
	VenueID             string
	Name                string
	SlotIntervalMinutes int32
}

type UpdateCourtParams struct {
	Current             model.Court
	Name                string
	SlotIntervalMinutes int32
	Status              string
}

type CourtRepository interface {
	ListCourts(ctx context.Context, venueID, organizationID string, activeOnly bool) ([]model.Court, error)
	GetCourt(ctx context.Context, courtID string) (model.Court, error)
	CreateCourt(ctx context.Context, input CreateCourtParams) (model.Court, error)
	UpdateCourt(ctx context.Context, input UpdateCourtParams) (model.Court, error)
	ArchiveCourt(ctx context.Context, current model.Court) (model.Court, error)
}
