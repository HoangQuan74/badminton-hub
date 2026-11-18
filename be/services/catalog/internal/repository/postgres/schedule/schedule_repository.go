package schedulepostgres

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
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/pricing"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	postgresHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/helper"
	db "github.com/kainguyen/badminton-hub/be/services/catalog/internal/storage/postgres/generated/sqlc"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/storage/postgres/transaction"
)

const localDateLayout = "2006-01-02"

// Repository implements the schedule and pricing ports over catalog.* tables.
type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

var (
	_ schedule.ScheduleRepository = (*Repository)(nil)
	_ pricing.PricingRepository   = (*Repository)(nil)
)

func (r *Repository) UpsertVenueProjection(ctx context.Context, venue model.VenueProjection) (bool, error) {
	venueID, err := postgresHelper.ParseID(venue.VenueID)
	if err != nil {
		return false, err
	}
	organizationID, err := postgresHelper.ParseID(venue.OrganizationID)
	if err != nil {
		return false, err
	}
	rows, err := r.queries.UpsertVenueProjection(ctx, db.UpsertVenueProjectionParams{
		VenueID:        venueID,
		OrganizationID: organizationID,
		Timezone:       venue.Timezone,
		VenueStatus:    venue.Status,
		VenueVersion:   venue.Version,
	})
	if err != nil {
		return false, fmt.Errorf("upsert venue projection: %w", err)
	}
	return rows == 1, nil
}

func (r *Repository) GetVenueSchedule(ctx context.Context, venueID, fromDate string) (model.VenueSchedule, error) {
	id, err := postgresHelper.ParseID(venueID)
	if err != nil {
		return model.VenueSchedule{}, err
	}
	row, err := r.queries.GetVenueSchedule(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.VenueSchedule{}, catalogException.ErrVenueNotSynced
	}
	if err != nil {
		return model.VenueSchedule{}, fmt.Errorf("get venue schedule: %w", err)
	}

	result := model.VenueSchedule{
		VenueID:        row.VenueID.String(),
		OrganizationID: row.OrganizationID.String(),
		Timezone:       row.Timezone,
		VenueStatus:    row.VenueStatus,
		HoursVersion:   row.HoursVersion,
		PricingVersion: row.PricingVersion,
		Days:           []model.OperatingDay{},
		Exceptions:     []model.ScheduleException{},
	}

	days, err := r.queries.ListOperatingHours(ctx, id)
	if err != nil {
		return model.VenueSchedule{}, fmt.Errorf("list operating hours: %w", err)
	}
	for _, day := range days {
		result.Days = append(result.Days, model.OperatingDay{
			DayOfWeek:    int32(day.DayOfWeek),
			OpensMinute:  int32(day.OpensMinute),
			ClosesMinute: int32(day.ClosesMinute),
		})
	}

	if fromDate == "" {
		return result, nil
	}
	from, err := dateValue(fromDate)
	if err != nil {
		return model.VenueSchedule{}, err
	}
	exceptions, err := r.queries.ListScheduleExceptions(ctx, db.ListScheduleExceptionsParams{VenueID: id, FromDate: from})
	if err != nil {
		return model.VenueSchedule{}, fmt.Errorf("list schedule exceptions: %w", err)
	}
	for _, item := range exceptions {
		result.Exceptions = append(result.Exceptions, exceptionModel(item.ID, item.VenueID, item.LocalDate, item.IsClosed, item.OpensMinute, item.ClosesMinute, item.Reason, item.CreatedAt))
	}
	return result, nil
}

// ReplaceOperatingHours bumps the version first so a stale writer changes nothing.
func (r *Repository) ReplaceOperatingHours(ctx context.Context, params schedule.ReplaceOperatingHoursParams) error {
	venueID, organizationID, actorID, err := parseScope(params.VenueID, params.OrganizationID, params.ActorID)
	if err != nil {
		return err
	}
	return transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		updated, err := queries.BumpHoursVersion(ctx, db.BumpHoursVersionParams{
			ActorID:         actorID,
			VenueID:         venueID,
			OrganizationID:  organizationID,
			ExpectedVersion: params.ExpectedVersion,
		})
		if err != nil {
			return fmt.Errorf("bump hours version: %w", err)
		}
		if updated != 1 {
			return catalogException.ErrVersionConflict
		}
		if err := queries.DeleteOperatingHours(ctx, venueID); err != nil {
			return fmt.Errorf("delete operating hours: %w", err)
		}
		for _, day := range params.Days {
			if err := queries.InsertOperatingHour(ctx, db.InsertOperatingHourParams{
				VenueID:      venueID,
				DayOfWeek:    int16(day.DayOfWeek),
				OpensMinute:  int16(day.OpensMinute),
				ClosesMinute: int16(day.ClosesMinute),
			}); err != nil {
				return fmt.Errorf("insert operating hour: %w", err)
			}
		}
		return nil
	})
}

func (r *Repository) CreateScheduleException(ctx context.Context, params schedule.CreateScheduleExceptionParams) (model.ScheduleException, error) {
	venueID, err := postgresHelper.ParseID(params.VenueID)
	if err != nil {
		return model.ScheduleException{}, err
	}
	actorID, err := postgresHelper.ParseID(params.ActorID)
	if err != nil {
		return model.ScheduleException{}, err
	}
	date, err := dateValue(params.LocalDate)
	if err != nil {
		return model.ScheduleException{}, err
	}
	insert := db.CreateScheduleExceptionParams{
		ID:        uuid.New(),
		VenueID:   venueID,
		LocalDate: date,
		IsClosed:  params.IsClosed,
		Reason:    params.Reason,
		CreatedBy: actorID,
	}
	if !params.IsClosed {
		insert.OpensMinute = pgtype.Int2{Int16: int16(params.OpensMinute), Valid: true}
		insert.ClosesMinute = pgtype.Int2{Int16: int16(params.ClosesMinute), Valid: true}
	}
	row, err := r.queries.CreateScheduleException(ctx, insert)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return model.ScheduleException{}, catalogException.ErrExceptionDateExists
	}
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return model.ScheduleException{}, catalogException.ErrVenueNotSynced
	}
	if err != nil {
		return model.ScheduleException{}, fmt.Errorf("create schedule exception: %w", err)
	}
	return exceptionModel(row.ID, row.VenueID, row.LocalDate, row.IsClosed, row.OpensMinute, row.ClosesMinute, row.Reason, row.CreatedAt), nil
}

func (r *Repository) GetScheduleException(ctx context.Context, exceptionID string) (model.ScheduleException, error) {
	id, err := postgresHelper.ParseID(exceptionID)
	if err != nil {
		return model.ScheduleException{}, catalogException.ErrNotFound
	}
	row, err := r.queries.GetScheduleException(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ScheduleException{}, catalogException.ErrNotFound
	}
	if err != nil {
		return model.ScheduleException{}, fmt.Errorf("get schedule exception: %w", err)
	}
	return exceptionModel(row.ID, row.VenueID, row.LocalDate, row.IsClosed, row.OpensMinute, row.ClosesMinute, row.Reason, row.CreatedAt), nil
}

func (r *Repository) DeleteScheduleException(ctx context.Context, exceptionID, venueID string) error {
	id, err := postgresHelper.ParseID(exceptionID)
	if err != nil {
		return catalogException.ErrNotFound
	}
	venue, err := postgresHelper.ParseID(venueID)
	if err != nil {
		return catalogException.ErrNotFound
	}
	deleted, err := r.queries.DeleteScheduleException(ctx, db.DeleteScheduleExceptionParams{ID: id, VenueID: venue})
	if err != nil {
		return fmt.Errorf("delete schedule exception: %w", err)
	}
	if deleted == 0 {
		return catalogException.ErrNotFound
	}
	return nil
}

func (r *Repository) ListPricingRules(ctx context.Context, venueID string) ([]model.PricingRule, error) {
	id, err := postgresHelper.ParseID(venueID)
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListPricingRules(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list pricing rules: %w", err)
	}
	rules := make([]model.PricingRule, 0, len(rows))
	for _, row := range rows {
		rule := model.PricingRule{
			ID:              row.ID.String(),
			DayType:         row.DayType,
			StartMinute:     int32(row.StartMinute),
			EndMinute:       int32(row.EndMinute),
			PricePerHourVND: row.PricePerHourVnd,
			Priority:        int32(row.Priority),
		}
		if row.CourtID.Valid {
			rule.CourtID = uuid.UUID(row.CourtID.Bytes).String()
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func (r *Repository) ReplacePricingRules(ctx context.Context, params pricing.ReplacePricingRulesParams) error {
	venueID, organizationID, actorID, err := parseScope(params.VenueID, params.OrganizationID, params.ActorID)
	if err != nil {
		return err
	}
	return transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		updated, err := queries.BumpPricingVersion(ctx, db.BumpPricingVersionParams{
			ActorID:         actorID,
			VenueID:         venueID,
			OrganizationID:  organizationID,
			ExpectedVersion: params.ExpectedVersion,
		})
		if err != nil {
			return fmt.Errorf("bump pricing version: %w", err)
		}
		if updated != 1 {
			return catalogException.ErrVersionConflict
		}
		if err := queries.DeletePricingRules(ctx, venueID); err != nil {
			return fmt.Errorf("delete pricing rules: %w", err)
		}
		for _, rule := range params.Rules {
			insert := db.InsertPricingRuleParams{
				ID:              uuid.New(),
				VenueID:         venueID,
				OrganizationID:  organizationID,
				DayType:         rule.DayType,
				StartMinute:     int16(rule.StartMinute),
				EndMinute:       int16(rule.EndMinute),
				PricePerHourVnd: rule.PricePerHourVND,
				Priority:        int16(rule.Priority),
			}
			if rule.CourtID != "" {
				courtID, err := postgresHelper.ParseID(rule.CourtID)
				if err != nil {
					return err
				}
				insert.CourtID = pgtype.UUID{Bytes: courtID, Valid: true}
			}
			if err := queries.InsertPricingRule(ctx, insert); err != nil {
				return fmt.Errorf("insert pricing rule: %w", err)
			}
		}
		return nil
	})
}

func parseScope(venueID, organizationID, actorID string) (uuid.UUID, uuid.UUID, pgtype.UUID, error) {
	venue, err := postgresHelper.ParseID(venueID)
	if err != nil {
		return uuid.Nil, uuid.Nil, pgtype.UUID{}, err
	}
	organization, err := postgresHelper.ParseID(organizationID)
	if err != nil {
		return uuid.Nil, uuid.Nil, pgtype.UUID{}, err
	}
	actor, err := postgresHelper.ParseID(actorID)
	if err != nil {
		return uuid.Nil, uuid.Nil, pgtype.UUID{}, err
	}
	return venue, organization, pgtype.UUID{Bytes: actor, Valid: true}, nil
}

func dateValue(value string) (pgtype.Date, error) {
	date, err := time.Parse(localDateLayout, value)
	if err != nil {
		return pgtype.Date{}, catalogException.ErrInvalidInput
	}
	return pgtype.Date{Time: date, Valid: true}, nil
}

func exceptionModel(id, venueID uuid.UUID, date pgtype.Date, isClosed bool, opens, closes pgtype.Int2, reason string, createdAt pgtype.Timestamptz) model.ScheduleException {
	return model.ScheduleException{
		ID:           id.String(),
		VenueID:      venueID.String(),
		LocalDate:    date.Time.Format(localDateLayout),
		IsClosed:     isClosed,
		OpensMinute:  int32(opens.Int16),
		ClosesMinute: int32(closes.Int16),
		Reason:       reason,
		CreatedAt:    createdAt.Time,
	}
}
