package blockpostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	blockDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/block"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	postgresHelper "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/helper"
	db "github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/generated/sqlc"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/transaction"
)

const (
	localDateLayout     = "2006-01-02"
	exclusionViolation  = "23P01"
	overlapConstraintID = "court_occupancies_no_overlap"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

var _ blockDomain.BlockRepository = (*Repository)(nil)

func (r *Repository) CreateBlock(ctx context.Context, params blockDomain.CreateBlockParams) (model.CourtBlock, bool, error) {
	value := params.Block
	ids, err := parseIDs(value.ID, value.CourtID, value.VenueID, value.OrganizationID, params.ActorID)
	if err != nil {
		return model.CourtBlock{}, false, err
	}
	blockID, courtID, venueID, organizationID, actorID := ids[0], ids[1], ids[2], ids[3], ids[4]
	localDate, err := dateValue(value.LocalDate)
	if err != nil {
		return model.CourtBlock{}, false, err
	}
	key := db.ClaimIdempotencyKeyParams{
		ActorID:        actorID,
		Operation:      constant.OperationCreateCourtBlock,
		IdempotencyKey: params.IdempotencyKey,
		RequestHash:    params.RequestHash,
	}

	var replayID uuid.UUID
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		// Concurrent requests with the same key wait here for the first one.
		claimed, err := queries.ClaimIdempotencyKey(ctx, key)
		if err != nil {
			return fmt.Errorf("claim idempotency key: %w", err)
		}
		if claimed == 0 {
			existing, err := queries.GetIdempotencyKey(ctx, db.GetIdempotencyKeyParams{
				ActorID: actorID, Operation: key.Operation, IdempotencyKey: key.IdempotencyKey,
			})
			if err != nil {
				return fmt.Errorf("read idempotency key: %w", err)
			}
			if existing.RequestHash != params.RequestHash || !existing.ResourceID.Valid {
				return bookingException.ErrIdempotencyKeyReused
			}
			replayID = existing.ResourceID.Bytes
			return nil
		}

		if err := queries.LockCourtTimeline(ctx, courtID); err != nil {
			return fmt.Errorf("lock court timeline: %w", err)
		}
		if err := postgresHelper.ExpireOverdueHoldsOnCourt(ctx, queries, courtID); err != nil {
			return err
		}
		if err := queries.InsertCourtOccupancy(ctx, db.InsertCourtOccupancyParams{
			ID:             blockID,
			OrganizationID: organizationID,
			VenueID:        venueID,
			CourtID:        courtID,
			Kind:           constant.OccupancyKindBlock,
			StartsAt:       value.StartsAt,
			EndsAt:         value.EndsAt,
		}); err != nil {
			return err
		}
		if err := queries.InsertCourtBlock(ctx, db.InsertCourtBlockParams{
			ID:          blockID,
			Reason:      value.Reason,
			Note:        value.Note,
			Timezone:    value.Timezone,
			LocalDate:   localDate,
			StartMinute: int16(value.StartMinute),
			EndMinute:   int16(value.EndMinute),
			CreatedBy:   actorID,
		}); err != nil {
			return fmt.Errorf("insert court block: %w", err)
		}
		return queries.SetIdempotencyResource(ctx, db.SetIdempotencyResourceParams{
			ResourceID: pgtype.UUID{Bytes: blockID, Valid: true}, ActorID: actorID,
			Operation: key.Operation, IdempotencyKey: key.IdempotencyKey,
		})
	})

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == exclusionViolation && pgErr.ConstraintName == overlapConstraintID {
		return model.CourtBlock{}, false, r.conflict(ctx, courtID, value.StartsAt, value.EndsAt)
	}
	if err != nil {
		if errors.Is(err, bookingException.ErrIdempotencyKeyReused) {
			return model.CourtBlock{}, false, err
		}
		return model.CourtBlock{}, false, fmt.Errorf("create court block: %w", err)
	}
	if replayID != uuid.Nil {
		replayed, err := r.GetBlock(ctx, replayID.String())
		return replayed, true, err
	}
	created, err := r.GetBlock(ctx, blockID.String())
	return created, false, err
}

// conflict reports the active ranges that blocked the insert. The list may be
// empty if they were released in the meantime; the caller may retry.
func (r *Repository) conflict(ctx context.Context, courtID uuid.UUID, startsAt, endsAt time.Time) error {
	rows, err := r.queries.ListOverlappingOccupancies(ctx, db.ListOverlappingOccupanciesParams{CourtID: courtID, StartsAt: startsAt, EndsAt: endsAt})
	if err != nil {
		return fmt.Errorf("list overlapping occupancies: %w", err)
	}
	conflict := &bookingException.CourtTimeConflictError{Conflicts: make([]model.TimeRange, 0, len(rows))}
	for _, row := range rows {
		conflict.Conflicts = append(conflict.Conflicts, model.TimeRange{Kind: row.Kind, StartsAt: row.StartsAt, EndsAt: row.EndsAt})
	}
	return conflict
}

func (r *Repository) GetBlock(ctx context.Context, blockID string) (model.CourtBlock, error) {
	id, err := uuid.Parse(blockID)
	if err != nil {
		return model.CourtBlock{}, bookingException.ErrNotFound
	}
	row, err := r.queries.GetCourtBlock(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CourtBlock{}, bookingException.ErrNotFound
	}
	if err != nil {
		return model.CourtBlock{}, fmt.Errorf("get court block: %w", err)
	}
	return blockModel(db.ListCourtBlocksByVenueDateRow(row)), nil
}

func (r *Repository) ListBlocks(ctx context.Context, venueID, organizationID, localDate string) ([]model.CourtBlock, error) {
	ids, err := parseIDs(venueID, organizationID)
	if err != nil {
		return nil, err
	}
	date, err := dateValue(localDate)
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListCourtBlocksByVenueDate(ctx, db.ListCourtBlocksByVenueDateParams{VenueID: ids[0], OrganizationID: ids[1], LocalDate: date})
	if err != nil {
		return nil, fmt.Errorf("list court blocks: %w", err)
	}
	blocks := make([]model.CourtBlock, 0, len(rows))
	for _, row := range rows {
		blocks = append(blocks, blockModel(row))
	}
	return blocks, nil
}

func (r *Repository) ReleaseBlock(ctx context.Context, blockID, organizationID, actorID string) (model.CourtBlock, error) {
	ids, err := parseIDs(blockID, organizationID, actorID)
	if err != nil {
		return model.CourtBlock{}, err
	}
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		updated, err := queries.DeactivateOccupancy(ctx, db.DeactivateOccupancyParams{ID: ids[0], OrganizationID: ids[1]})
		if err != nil {
			return fmt.Errorf("deactivate occupancy: %w", err)
		}
		if updated == 0 {
			return bookingException.ErrBlockAlreadyReleased
		}
		return queries.MarkCourtBlockReleased(ctx, db.MarkCourtBlockReleasedParams{
			ReleasedBy: pgtype.UUID{Bytes: ids[2], Valid: true}, ID: ids[0],
		})
	})
	if err != nil {
		return model.CourtBlock{}, err
	}
	return r.GetBlock(ctx, blockID)
}

func blockModel(row db.ListCourtBlocksByVenueDateRow) model.CourtBlock {
	result := model.CourtBlock{
		ID:             row.ID.String(),
		CourtID:        row.CourtID.String(),
		VenueID:        row.VenueID.String(),
		OrganizationID: row.OrganizationID.String(),
		StartsAt:       row.StartsAt.UTC(),
		EndsAt:         row.EndsAt.UTC(),
		LocalDate:      row.LocalDate.Time.Format(localDateLayout),
		StartMinute:    int32(row.StartMinute),
		EndMinute:      int32(row.EndMinute),
		Timezone:       row.Timezone,
		Reason:         row.Reason,
		Note:           row.Note,
		Active:         row.Active,
		CreatedBy:      row.CreatedBy.String(),
		CreatedAt:      row.CreatedAt.UTC(),
	}
	if row.ReleasedAt.Valid {
		releasedAt := row.ReleasedAt.Time.UTC()
		result.ReleasedAt = &releasedAt
	}
	return result
}

func parseIDs(values ...string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, bookingException.ErrInvalidInput
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func dateValue(value string) (pgtype.Date, error) {
	date, err := time.Parse(localDateLayout, value)
	if err != nil {
		return pgtype.Date{}, bookingException.ErrInvalidInput
	}
	return pgtype.Date{Time: date, Valid: true}, nil
}
