package courtpostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	postgresHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/helper"
	db "github.com/kainguyen/badminton-hub/be/services/catalog/internal/storage/postgres/generated/sqlc"
)

type Repository struct {
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: db.New(pool)}
}

func (r *Repository) ListCourts(ctx context.Context, venueID, organizationID string, activeOnly bool) ([]model.Court, error) {
	venue, err := postgresHelper.ParseID(venueID)
	if err != nil {
		return nil, err
	}

	organization, err := postgresHelper.ParseID(organizationID)
	if err != nil {
		return nil, err
	}

	rows, err := r.queries.ListCourtsByVenue(ctx, db.ListCourtsByVenueParams{
		VenueID:        venue,
		OrganizationID: organization,
		ActiveOnly:     activeOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("list courts: %w", err)
	}

	courts := make([]model.Court, 0, len(rows))
	for _, row := range rows {
		courts = append(courts, courtModel(db.GetCourtRow(row)))
	}

	return courts, nil
}

func (r *Repository) GetCourt(ctx context.Context, courtID string) (model.Court, error) {
	id, err := postgresHelper.ParseID(courtID)
	if err != nil {
		return model.Court{}, err
	}

	row, err := r.queries.GetCourt(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Court{}, catalogException.ErrNotFound
	}

	if err != nil {
		return model.Court{}, fmt.Errorf("get court: %w", err)
	}

	return courtModel(db.GetCourtRow(row)), nil
}

func (r *Repository) CreateCourt(ctx context.Context, input courtDomain.CreateCourtParams) (model.Court, error) {
	venue, err := postgresHelper.ParseID(input.VenueID)
	if err != nil {
		return model.Court{}, err
	}

	organization, err := postgresHelper.ParseID(input.OrganizationID)
	if err != nil {
		return model.Court{}, err
	}

	row, err := r.queries.CreateCourt(ctx, db.CreateCourtParams{
		ID:                  uuid.New(),
		VenueID:             venue,
		OrganizationID:      organization,
		Name:                input.Name,
		SlotIntervalMinutes: input.SlotIntervalMinutes,
	})
	if err != nil {
		return model.Court{}, catalogException.CourtWriteError("create court", err)
	}

	return courtModel(db.GetCourtRow(row)), nil
}

func (r *Repository) UpdateCourt(ctx context.Context, input courtDomain.UpdateCourtParams) (model.Court, error) {
	id, err := postgresHelper.ParseID(input.Current.ID)
	if err != nil {
		return model.Court{}, err
	}

	venue, err := postgresHelper.ParseID(input.Current.VenueID)
	if err != nil {
		return model.Court{}, err
	}

	organization, err := postgresHelper.ParseID(input.Current.OrganizationID)
	if err != nil {
		return model.Court{}, err
	}

	row, err := r.queries.UpdateCourt(ctx, db.UpdateCourtParams{
		ID:                  id,
		VenueID:             venue,
		OrganizationID:      organization,
		Name:                input.Name,
		SlotIntervalMinutes: input.SlotIntervalMinutes,
		Status:              input.Status,
	})
	if err != nil {
		return model.Court{}, catalogException.CourtWriteError("update court", err)
	}

	return courtModel(db.GetCourtRow(row)), nil
}

func (r *Repository) ArchiveCourt(ctx context.Context, court model.Court) (model.Court, error) {
	id, err := postgresHelper.ParseID(court.ID)
	if err != nil {
		return model.Court{}, err
	}

	venue, err := postgresHelper.ParseID(court.VenueID)
	if err != nil {
		return model.Court{}, err
	}

	organization, err := postgresHelper.ParseID(court.OrganizationID)
	if err != nil {
		return model.Court{}, err
	}

	row, err := r.queries.ArchiveCourt(ctx, db.ArchiveCourtParams{
		ID:             id,
		VenueID:        venue,
		OrganizationID: organization,
	})
	if err != nil {
		return model.Court{}, catalogException.CourtWriteError("archive court", err)
	}

	return courtModel(db.GetCourtRow(row)), nil
}

func courtModel(row db.GetCourtRow) model.Court {
	return model.Court{
		ID:                  row.ID.String(),
		VenueID:             row.VenueID.String(),
		OrganizationID:      row.OrganizationID.String(),
		Name:                row.Name,
		Status:              row.Status,
		SlotIntervalMinutes: row.SlotIntervalMinutes,
		CreatedAt:           row.CreatedAt.Time,
		UpdatedAt:           row.UpdatedAt.Time,
	}
}

var _ courtDomain.CourtRepository = (*Repository)(nil)
