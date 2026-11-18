package bookingpostgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	postgresHelper "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/helper"
	db "github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/generated/sqlc"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/transaction"
)

const (
	localDateLayout    = "2006-01-02"
	exclusionViolation = "23P01"
	overlapConstraint  = "court_occupancies_no_overlap"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

var _ bookingDomain.BookingRepository = (*Repository)(nil)

func (r *Repository) CreateHold(ctx context.Context, params bookingDomain.CreateHoldParams) (model.Booking, bool, error) {
	value := params.Booking
	ids, err := parseIDs(value.ID, value.CourtID, value.VenueID, value.OrganizationID, params.ActorID)
	if err != nil {
		return model.Booking{}, false, err
	}
	bookingID, courtID, venueID, organizationID, actorID := ids[0], ids[1], ids[2], ids[3], ids[4]
	localDate, err := dateValue(value.LocalDate)
	if err != nil {
		return model.Booking{}, false, err
	}
	var commission []byte
	if value.Commission != nil {
		if commission, err = json.Marshal(value.Commission); err != nil {
			return model.Booking{}, false, err
		}
	}
	key := db.ClaimIdempotencyKeyParams{ActorID: actorID, Operation: constant.OperationCreateBookingHold, IdempotencyKey: params.IdempotencyKey, RequestHash: params.RequestHash}

	var replayID uuid.UUID
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		claimed, err := queries.ClaimIdempotencyKey(ctx, key)
		if err != nil {
			return fmt.Errorf("claim idempotency key: %w", err)
		}
		if claimed == 0 {
			existing, err := queries.GetIdempotencyKey(ctx, db.GetIdempotencyKeyParams{ActorID: actorID, Operation: key.Operation, IdempotencyKey: key.IdempotencyKey})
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
			ID: bookingID, OrganizationID: organizationID, VenueID: venueID, CourtID: courtID,
			Kind: constant.OccupancyKindBooking, StartsAt: value.StartsAt, EndsAt: value.EndsAt,
		}); err != nil {
			return err
		}
		if err := queries.InsertBooking(ctx, db.InsertBookingParams{
			ID: bookingID, OrganizationID: organizationID, VenueID: venueID, CourtID: courtID,
			CustomerID: pgtype.UUID{Bytes: actorID, Valid: true}, Source: value.Source, Status: value.Status,
			Timezone: value.Timezone, LocalDate: localDate, StartMinute: int16(value.StartMinute), EndMinute: int16(value.EndMinute),
			StartsAt: value.StartsAt, EndsAt: value.EndsAt, HoldExpiresAt: pgtype.Timestamptz{Time: *value.HoldExpiresAt, Valid: true},
			BaseAmountVnd: value.TotalAmountVND, TotalAmountVnd: value.TotalAmountVND, PricingSnapshot: params.PricingSnapshot,
			CancellationPolicyCode: value.CancellationPolicyCode, CreatedBy: actorID,
			PlatformFeeVnd: value.PlatformFeeVND, VenueReceivableVnd: value.VenueReceivableVND, CommissionSnapshot: commission,
		}); err != nil {
			return fmt.Errorf("insert booking: %w", err)
		}
		if err := queries.InsertBookingTransition(ctx, db.InsertBookingTransitionParams{
			ID: uuid.New(), BookingID: bookingID, ToStatus: value.Status, ActorType: constant.ActorTypeCustomer,
			ActorID: pgtype.UUID{Bytes: actorID, Valid: true}, Reason: constant.TransitionReasonCreated,
		}); err != nil {
			return fmt.Errorf("insert booking transition: %w", err)
		}
		return queries.SetIdempotencyResource(ctx, db.SetIdempotencyResourceParams{
			ResourceID: pgtype.UUID{Bytes: bookingID, Valid: true}, ActorID: actorID, Operation: key.Operation, IdempotencyKey: key.IdempotencyKey,
		})
	})

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == exclusionViolation && pgErr.ConstraintName == overlapConstraint {
		return model.Booking{}, false, bookingException.ErrCourtTimeUnavailable
	}
	if err != nil {
		if errors.Is(err, bookingException.ErrIdempotencyKeyReused) {
			return model.Booking{}, false, err
		}
		return model.Booking{}, false, fmt.Errorf("create hold: %w", err)
	}
	if replayID != uuid.Nil {
		replayed, err := r.GetBooking(ctx, replayID.String())
		return replayed, true, err
	}
	created, err := r.GetBooking(ctx, bookingID.String())
	return created, false, err
}

func (r *Repository) GetBooking(ctx context.Context, bookingID string) (model.Booking, error) {
	id, err := uuid.Parse(bookingID)
	if err != nil {
		return model.Booking{}, bookingException.ErrNotFound
	}
	row, err := r.queries.GetBooking(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Booking{}, bookingException.ErrNotFound
	}
	if err != nil {
		return model.Booking{}, fmt.Errorf("get booking: %w", err)
	}
	return bookingModel(row)
}

func (r *Repository) ListCustomerBookings(ctx context.Context, customerID string, after *bookingDomain.Cursor, limit int32) ([]model.Booking, error) {
	customer, err := uuid.Parse(customerID)
	if err != nil {
		return nil, bookingException.ErrInvalidInput
	}
	params := db.ListCustomerBookingsParams{CustomerID: pgtype.UUID{Bytes: customer, Valid: true}, RowLimit: limit}
	if after != nil {
		afterID, err := uuid.Parse(after.ID)
		if err != nil {
			return nil, bookingException.ErrInvalidInput
		}
		params.BeforeCreatedAt = pgtype.Timestamptz{Time: after.CreatedAt, Valid: true}
		params.BeforeID = pgtype.UUID{Bytes: afterID, Valid: true}
	}
	rows, err := r.queries.ListCustomerBookings(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list customer bookings: %w", err)
	}
	items := make([]model.Booking, 0, len(rows))
	for _, row := range rows {
		item, err := bookingModel(db.GetBookingRow(row))
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *Repository) ExpireOverdueHolds(ctx context.Context, limit int32) (int, bool, error) {
	expired, skipped := 0, false
	err := transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		locked, err := queries.TryJobLock(ctx, constant.JobExpireHolds)
		if err != nil {
			return fmt.Errorf("job lock: %w", err)
		}
		if !locked {
			skipped = true
			return nil
		}
		rows, err := queries.ExpireOverdueHolds(ctx, limit)
		if err != nil {
			return fmt.Errorf("expire holds: %w", err)
		}
		items := make([]postgresHelper.ExpiredHold, 0, len(rows))
		for _, row := range rows {
			items = append(items, postgresHelper.ExpiredHold{ID: row.ID, FromStatus: row.FromStatus})
		}
		expired = len(items)
		return postgresHelper.ReleaseExpiredHolds(ctx, queries, items)
	})
	if err != nil {
		return 0, false, err
	}
	return expired, skipped, nil
}

func (r *Repository) ListActiveOccupancies(ctx context.Context, venueIDs []string, from, to time.Time) ([]model.Occupancy, error) {
	ids, err := parseIDs(venueIDs...)
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListActiveOccupanciesForVenues(ctx, db.ListActiveOccupanciesForVenuesParams{VenueIds: ids, FromAt: from, ToAt: to})
	if err != nil {
		return nil, fmt.Errorf("list occupancies: %w", err)
	}
	items := make([]model.Occupancy, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.Occupancy{VenueID: row.VenueID.String(), CourtID: row.CourtID.String(), StartsAt: row.StartsAt, EndsAt: row.EndsAt})
	}
	return items, nil
}

func (r *Repository) TransitionBooking(ctx context.Context, bookingID string, decide func(model.Booking) (*bookingDomain.StatusChange, error)) (model.Booking, error) {
	id, err := uuid.Parse(bookingID)
	if err != nil {
		return model.Booking{}, bookingException.ErrNotFound
	}
	var result model.Booking
	err = transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		row, err := queries.LockBooking(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return bookingException.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock booking: %w", err)
		}
		current, err := bookingModel(db.GetBookingRow(row))
		if err != nil {
			return err
		}
		change, err := decide(current)
		if err != nil || change == nil {
			result = current
			return err
		}
		if !bookingDomain.CanTransition(current.Status, change.To) {
			return bookingException.ErrBookingNotPayable
		}
		expires := pgtype.Timestamptz{}
		if change.HoldExpiresAt != nil {
			expires = pgtype.Timestamptz{Time: *change.HoldExpiresAt, Valid: true}
		}
		if err := queries.UpdateBookingStatus(ctx, db.UpdateBookingStatusParams{ID: id, Status: change.To, HoldExpiresAt: expires}); err != nil {
			return fmt.Errorf("update booking status: %w", err)
		}
		actor := pgtype.UUID{}
		if change.ActorID != "" {
			actorID, err := uuid.Parse(change.ActorID)
			if err != nil {
				return bookingException.ErrInvalidInput
			}
			actor = pgtype.UUID{Bytes: actorID, Valid: true}
		}
		if err := queries.InsertBookingTransition(ctx, db.InsertBookingTransitionParams{
			ID: uuid.New(), BookingID: id, FromStatus: pgtype.Text{String: current.Status, Valid: true}, ToStatus: change.To,
			ActorType: change.ActorType, ActorID: actor, Reason: change.Reason,
		}); err != nil {
			return fmt.Errorf("insert booking transition: %w", err)
		}
		if change.ReleaseCourt {
			if err := queries.DeactivateOccupancies(ctx, []uuid.UUID{id}); err != nil {
				return fmt.Errorf("release court: %w", err)
			}
		}
		if event := change.Event; event != nil {
			if err := insertOutboxEvent(ctx, queries, *event); err != nil {
				return err
			}
		}
		current.Status = change.To
		current.HoldExpiresAt = change.HoldExpiresAt
		result = current
		return nil
	})
	if err != nil {
		return model.Booking{}, err
	}
	return result, nil
}

func insertOutboxEvent(ctx context.Context, queries *db.Queries, event model.OutboxEvent) error {
	ids, err := parseIDs(event.ID, event.AggregateID)
	if err != nil {
		return err
	}
	organization := pgtype.UUID{}
	if event.OrganizationID != "" {
		organizationID, err := uuid.Parse(event.OrganizationID)
		if err != nil {
			return bookingException.ErrInvalidInput
		}
		organization = pgtype.UUID{Bytes: organizationID, Valid: true}
	}
	if err := queries.InsertBookingOutboxEvent(ctx, db.InsertBookingOutboxEventParams{
		ID: ids[0], EventType: event.EventType, Topic: event.Topic, MessageKey: event.Key, AggregateID: ids[1],
		OrganizationID: organization, Payload: event.Payload, OccurredAt: event.OccurredAt,
	}); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func bookingModel(row db.GetBookingRow) (model.Booking, error) {
	var snapshot model.PricingSnapshot
	if err := json.Unmarshal(row.PricingSnapshot, &snapshot); err != nil {
		return model.Booking{}, fmt.Errorf("decode pricing snapshot: %w", err)
	}
	result := model.Booking{
		ID:                     row.ID.String(),
		CourtID:                row.CourtID.String(),
		VenueID:                row.VenueID.String(),
		OrganizationID:         row.OrganizationID.String(),
		Source:                 row.Source,
		Status:                 row.Status,
		Timezone:               row.Timezone,
		LocalDate:              row.LocalDate.Time.Format(localDateLayout),
		StartMinute:            int32(row.StartMinute),
		EndMinute:              int32(row.EndMinute),
		StartsAt:               row.StartsAt.UTC(),
		EndsAt:                 row.EndsAt.UTC(),
		TotalAmountVND:         row.TotalAmountVnd,
		PriceLines:             snapshot.Lines,
		CancellationPolicyCode: row.CancellationPolicyCode,
		CreatedAt:              row.CreatedAt.UTC(),
		PlatformFeeVND:         row.PlatformFeeVnd,
		VenueReceivableVND:     row.VenueReceivableVnd,
	}
	if len(row.CommissionSnapshot) > 0 {
		var commission model.CommissionSnapshot
		if err := json.Unmarshal(row.CommissionSnapshot, &commission); err != nil {
			return model.Booking{}, fmt.Errorf("decode commission snapshot: %w", err)
		}
		result.Commission = &commission
	}
	if row.CustomerID.Valid {
		result.CustomerID = uuid.UUID(row.CustomerID.Bytes).String()
	}
	if row.HoldExpiresAt.Valid {
		expires := row.HoldExpiresAt.Time.UTC()
		result.HoldExpiresAt = &expires
	}
	return result, nil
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
