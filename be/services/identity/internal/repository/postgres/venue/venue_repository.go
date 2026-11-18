package venuepostgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/venue"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	postgresHelper "github.com/kainguyen/badminton-hub/be/services/identity/internal/repository/postgres/helper"
	db "github.com/kainguyen/badminton-hub/be/services/identity/internal/storage/postgres/generated/sqlc"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/storage/postgres/transaction"
)

func (r *Repository) ListPublicVenues(ctx context.Context) ([]model.Venue, error) {
	rows, err := r.queries.ListIdentityPublicVenues(ctx)
	if err != nil {
		return nil, fmt.Errorf("list public venues: %w", err)
	}

	items := make([]model.Venue, 0, len(rows))
	for _, row := range rows {
		items = append(items, venueModel(
			row.ID,
			row.OrganizationID,
			row.Name,
			row.Slug,
			row.Address,
			row.Timezone,
			row.Status,
		))
	}

	return items, nil
}

func (r *Repository) GetPublicVenue(ctx context.Context, slug string) (model.Venue, error) {
	row, err := r.queries.GetIdentityPublicVenueBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Venue{}, identityException.ErrTenantNotFound
	}

	if err != nil {
		return model.Venue{}, fmt.Errorf("get public venue: %w", err)
	}

	return venueModel(
		row.ID,
		row.OrganizationID,
		row.Name,
		row.Slug,
		row.Address,
		row.Timezone,
		row.Status,
	), nil
}

func (r *Repository) GetPublicVenueByID(ctx context.Context, venueID string) (model.Venue, error) {
	id, err := uuid.Parse(venueID)
	if err != nil {
		return model.Venue{}, identityException.ErrTenantInvalidInput
	}

	row, err := r.queries.GetIdentityPublicVenueByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Venue{}, identityException.ErrTenantNotFound
	}

	if err != nil {
		return model.Venue{}, fmt.Errorf("get public venue by ID: %w", err)
	}

	return venueModel(
		row.ID,
		row.OrganizationID,
		row.Name,
		row.Slug,
		row.Address,
		row.Timezone,
		row.Status,
	), nil
}

func (r *Repository) ListVenues(ctx context.Context, actorID string) ([]model.Venue, error) {
	actor, err := uuid.Parse(actorID)
	if err != nil {
		return nil, identityException.ErrTenantForbidden
	}

	rows, err := r.queries.ListIdentityTenantVenues(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("list tenant venues: %w", err)
	}

	items := make([]model.Venue, 0, len(rows))
	for _, row := range rows {
		items = append(items, venueModel(
			row.ID,
			row.OrganizationID,
			row.Name,
			row.Slug,
			row.Address,
			row.Timezone,
			row.Status,
		))
	}

	return items, nil
}

func (r *Repository) AuthorizeVenue(ctx context.Context, actorID, venueID string, requireOwner bool) (model.Venue, error) {
	actor, id, err := postgresHelper.ParseTenantScope(actorID, venueID)
	if err != nil {
		return model.Venue{}, err
	}

	row, err := r.queries.GetIdentityAuthorizedVenue(ctx, db.GetIdentityAuthorizedVenueParams{
		VenueID:      id,
		ActorID:      actor,
		RequireOwner: requireOwner,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Venue{}, identityException.ErrTenantForbidden
	}

	if err != nil {
		return model.Venue{}, fmt.Errorf("authorize venue: %w", err)
	}

	return venueModel(
		row.ID,
		row.OrganizationID,
		row.Name,
		row.Slug,
		row.Address,
		row.Timezone,
		row.Status,
	), nil
}

func (r *Repository) CreateVenue(ctx context.Context, actorID string, input venue.CreateVenueInput) (model.Venue, error) {
	actor, organization, err := postgresHelper.ParseTenantScope(actorID, input.OrganizationID)
	if err != nil {
		return model.Venue{}, err
	}

	row, err := r.queries.CreateIdentityVenue(ctx, db.CreateIdentityVenueParams{
		ID:             uuid.New(),
		ActorID:        actor,
		OrganizationID: organization,
		Name:           input.Name,
		Slug:           input.Slug,
		Address:        input.Address,
		Timezone:       input.Timezone,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Venue{}, identityException.ErrTenantForbidden
	}

	if err != nil {
		return model.Venue{}, identityException.TenantWriteError("create venue", err)
	}

	return venueModel(
		row.ID,
		row.OrganizationID,
		row.Name,
		row.Slug,
		row.Address,
		row.Timezone,
		row.Status,
	), nil
}

func (r *Repository) UpdateVenue(ctx context.Context, actorID, venueID string, input venue.UpdateVenueInput) (model.Venue, error) {
	actor, id, err := postgresHelper.ParseTenantScope(actorID, venueID)
	if err != nil {
		return model.Venue{}, err
	}

	row, err := r.queries.UpdateIdentityVenue(ctx, db.UpdateIdentityVenueParams{
		VenueID:  id,
		ActorID:  actor,
		Name:     postgresHelper.MapOptionalText(input.Name),
		Slug:     postgresHelper.MapOptionalText(input.Slug),
		Address:  postgresHelper.MapOptionalText(input.Address),
		Timezone: postgresHelper.MapOptionalText(input.Timezone),
	})
	if err != nil {
		return model.Venue{}, identityException.TenantWriteError("update venue", err)
	}

	return venueModel(
		row.ID,
		row.OrganizationID,
		row.Name,
		row.Slug,
		row.Address,
		row.Timezone,
		row.Status,
	), nil
}

func (r *Repository) ArchiveVenue(ctx context.Context, actorID, venueID string) (model.Venue, error) {
	actor, id, err := postgresHelper.ParseTenantScope(actorID, venueID)
	if err != nil {
		return model.Venue{}, err
	}

	row, err := r.queries.ArchiveIdentityVenue(ctx, db.ArchiveIdentityVenueParams{
		VenueID: id,
		ActorID: actor,
	})
	if err != nil {
		return model.Venue{}, identityException.TenantWriteError("archive venue", err)
	}

	return venueModel(
		row.ID,
		row.OrganizationID,
		row.Name,
		row.Slug,
		row.Address,
		row.Timezone,
		row.Status,
	), nil
}

func venueModel(id, organizationID uuid.UUID, name, slug, address, timezone, status string) model.Venue {
	return model.Venue{
		ID:             id.String(),
		OrganizationID: organizationID.String(),
		Name:           name,
		Slug:           slug,
		Address:        address,
		Timezone:       timezone,
		Status:         status,
	}
}

type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

func (r *Repository) TransitionVenueStatus(ctx context.Context, actorID, venueID, fromStatus, toStatus, note string) (model.Venue, error) {
	actor, id, err := postgresHelper.ParseTenantScope(actorID, venueID)
	if err != nil {
		return model.Venue{}, err
	}
	var result model.Venue
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		row, err := queries.TransitionIdentityVenueStatus(ctx, db.TransitionIdentityVenueStatusParams{ToStatus: toStatus, VenueID: id, FromStatus: fromStatus})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, lookupErr := queries.GetIdentityVenueStatus(ctx, id); errors.Is(lookupErr, pgx.ErrNoRows) {
				return identityException.ErrTenantNotFound
			}
			return identityException.ErrVenueStateConflict
		}
		if err != nil {
			return fmt.Errorf("transition venue status: %w", err)
		}
		if err := queries.InsertIdentityVenueReview(ctx, db.InsertIdentityVenueReviewParams{
			ID: uuid.New(), VenueID: id, ActorID: actor, FromStatus: fromStatus, ToStatus: toStatus, Note: note,
		}); err != nil {
			return fmt.Errorf("insert venue review: %w", err)
		}
		result = venueModel(row.ID, row.OrganizationID, row.Name, row.Slug, row.Address, row.Timezone, row.Status)
		return nil
	})
	return result, err
}

func (r *Repository) ListVenuesByStatus(ctx context.Context, status string) ([]model.Venue, error) {
	rows, err := r.queries.ListIdentityVenuesByStatus(ctx, status)
	if err != nil {
		return nil, fmt.Errorf("list venues by status: %w", err)
	}
	items := make([]model.Venue, 0, len(rows))
	for _, row := range rows {
		item := venueModel(row.ID, row.OrganizationID, row.Name, row.Slug, row.Address, row.Timezone, row.Status)
		item.OrganizationName = row.OrganizationName
		items = append(items, item)
	}
	return items, nil
}

// SearchPublicVenues escapes LIKE wildcards so user text matches literally.
func (r *Repository) SearchPublicVenues(ctx context.Context, query string) ([]model.Venue, error) {
	escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(query)
	rows, err := r.queries.SearchIdentityPublicVenues(ctx, escaped)
	if err != nil {
		return nil, fmt.Errorf("search public venues: %w", err)
	}
	items := make([]model.Venue, 0, len(rows))
	for _, row := range rows {
		items = append(items, venueModel(row.ID, row.OrganizationID, row.Name, row.Slug, row.Address, row.Timezone, row.Status))
	}
	return items, nil
}

func (r *Repository) GetOrganizationAccess(ctx context.Context, actorID, organizationID string) (model.VenueOrganizationAccess, error) {
	actor, organization, err := postgresHelper.ParseTenantScope(actorID, organizationID)
	if err != nil {
		return model.VenueOrganizationAccess{}, err
	}

	row, err := r.queries.GetVenueOrganizationAccess(ctx, db.GetVenueOrganizationAccessParams{
		OrganizationID: organization,
		ActorID:        actor,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.VenueOrganizationAccess{}, identityException.ErrTenantForbidden
	}

	if err != nil {
		return model.VenueOrganizationAccess{}, err
	}

	return model.VenueOrganizationAccess{
		Status: row.Status,
		Role:   row.Role,
	}, nil
}
