package commissionpostgres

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
	commissionDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/commission"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	db "github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/generated/sqlc"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/transaction"
)

const uniqueViolation = "23505"

type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

var _ commissionDomain.CommissionRepository = (*Repository)(nil)

// row is the shared shape of every commission rule query.
type row struct {
	ID             uuid.UUID
	Scope          string
	OrganizationID pgtype.UUID
	VenueID        pgtype.UUID
	RateBps        int32
	FixedFeeVnd    int64
	MinFeeVnd      int64
	MaxFeeVnd      pgtype.Int8
	Note           string
	Version        int32
	UpdatedBy      pgtype.UUID
	UpdatedAt      time.Time
}

func (r *Repository) Resolve(ctx context.Context, organizationID, venueID string) (model.CommissionRule, error) {
	result, err := r.queries.ResolveCommissionRule(ctx, db.ResolveCommissionRuleParams{
		OrganizationID: optionalUUID(organizationID), VenueID: optionalUUID(venueID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CommissionRule{}, bookingException.ErrNotFound
	}
	if err != nil {
		return model.CommissionRule{}, fmt.Errorf("resolve commission rule: %w", err)
	}
	return ruleModel(row(result)), nil
}

func (r *Repository) List(ctx context.Context) ([]model.CommissionRule, error) {
	rows, err := r.queries.ListCommissionRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("list commission rules: %w", err)
	}
	items := make([]model.CommissionRule, 0, len(rows))
	for _, item := range rows {
		items = append(items, ruleModel(row(item)))
	}
	return items, nil
}

func (r *Repository) Upsert(ctx context.Context, params commissionDomain.UpsertParams) (model.CommissionRule, error) {
	value := params.Rule
	actor := optionalUUID(params.ActorID)
	var saved model.CommissionRule
	err := transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		current, err := queries.LockCommissionRuleByTarget(ctx, db.LockCommissionRuleByTargetParams{
			Scope: value.Scope, OrganizationID: optionalUUID(value.OrganizationID), VenueID: optionalUUID(value.VenueID),
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if params.ExpectedVersion != 0 {
				return bookingException.ErrVersionConflict
			}
			id, err := uuid.Parse(params.NewID)
			if err != nil {
				return bookingException.ErrInvalidInput
			}
			created, err := queries.InsertCommissionRule(ctx, db.InsertCommissionRuleParams{
				ID: id, Scope: value.Scope, OrganizationID: optionalUUID(value.OrganizationID), VenueID: optionalUUID(value.VenueID),
				RateBps: value.RateBPS, FixedFeeVnd: value.FixedFeeVND, MinFeeVnd: value.MinFeeVND, MaxFeeVnd: optionalAmount(value.MaxFeeVND),
				Note: value.Note, ActorID: actor,
			})
			if err != nil {
				return err
			}
			saved = ruleModel(row(created))
		case err != nil:
			return fmt.Errorf("lock commission rule: %w", err)
		default:
			if current.Version != params.ExpectedVersion {
				return bookingException.ErrVersionConflict
			}
			updated, err := queries.UpdateCommissionRule(ctx, db.UpdateCommissionRuleParams{
				ID: current.ID, RateBps: value.RateBPS, FixedFeeVnd: value.FixedFeeVND, MinFeeVnd: value.MinFeeVND,
				MaxFeeVnd: optionalAmount(value.MaxFeeVND), Note: value.Note, ActorID: actor,
			})
			if err != nil {
				return fmt.Errorf("update commission rule: %w", err)
			}
			saved = ruleModel(row(updated))
		}
		return recordChange(ctx, queries, params.ChangeID, constant.CommissionChangeUpsert, saved, actor)
	})
	// Two admins creating the same target at once: the loser saw version 0.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return model.CommissionRule{}, bookingException.ErrVersionConflict
	}
	if err != nil {
		return model.CommissionRule{}, err
	}
	return saved, nil
}

func (r *Repository) Delete(ctx context.Context, ruleID string, expectedVersion int32, actorID, changeID string) error {
	id, err := uuid.Parse(ruleID)
	if err != nil {
		return bookingException.ErrNotFound
	}
	return transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		current, err := queries.LockCommissionRule(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return bookingException.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock commission rule: %w", err)
		}
		if current.Scope == constant.CommissionScopePlatform {
			return bookingException.ErrInvalidInput
		}
		if current.Version != expectedVersion {
			return bookingException.ErrVersionConflict
		}
		if err := queries.DeleteCommissionRule(ctx, id); err != nil {
			return fmt.Errorf("delete commission rule: %w", err)
		}
		return recordChange(ctx, queries, changeID, constant.CommissionChangeDelete, ruleModel(row(current)), optionalUUID(actorID))
	})
}

func recordChange(ctx context.Context, queries *db.Queries, changeID, action string, rule model.CommissionRule, actor pgtype.UUID) error {
	id, err := uuid.Parse(changeID)
	if err != nil {
		return bookingException.ErrInvalidInput
	}
	ruleID, err := uuid.Parse(rule.ID)
	if err != nil {
		return bookingException.ErrInvalidInput
	}
	payload, err := json.Marshal(struct {
		model.CommissionSnapshot
		OrganizationID string `json:"organization_id,omitempty"`
		VenueID        string `json:"venue_id,omitempty"`
		Note           string `json:"note"`
	}{rule.Snapshot(), rule.OrganizationID, rule.VenueID, rule.Note})
	if err != nil {
		return err
	}
	if err := queries.InsertCommissionRuleChange(ctx, db.InsertCommissionRuleChangeParams{
		ID: id, RuleID: ruleID, Action: action, Version: rule.Version, Rule: payload, ActorID: actor,
	}); err != nil {
		return fmt.Errorf("insert commission rule change: %w", err)
	}
	return nil
}

func ruleModel(value row) model.CommissionRule {
	result := model.CommissionRule{
		ID: value.ID.String(), Scope: value.Scope, RateBPS: value.RateBps, FixedFeeVND: value.FixedFeeVnd,
		MinFeeVND: value.MinFeeVnd, Note: value.Note, Version: value.Version, UpdatedAt: value.UpdatedAt.UTC(),
	}
	if value.OrganizationID.Valid {
		result.OrganizationID = uuid.UUID(value.OrganizationID.Bytes).String()
	}
	if value.VenueID.Valid {
		result.VenueID = uuid.UUID(value.VenueID.Bytes).String()
	}
	if value.MaxFeeVnd.Valid {
		maximum := value.MaxFeeVnd.Int64
		result.MaxFeeVND = &maximum
	}
	if value.UpdatedBy.Valid {
		result.UpdatedBy = uuid.UUID(value.UpdatedBy.Bytes).String()
	}
	return result
}

func optionalUUID(value string) pgtype.UUID {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func optionalAmount(value *int64) pgtype.Int8 {
	if value == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *value, Valid: true}
}
