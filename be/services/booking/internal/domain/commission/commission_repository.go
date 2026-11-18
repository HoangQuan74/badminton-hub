package commission

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

// UpsertParams replaces the rule of one target. ExpectedVersion 0 creates it.
type UpsertParams struct {
	Rule            model.CommissionRule
	ExpectedVersion int32
	ActorID         string
	NewID           string
	ChangeID        string
}

type CommissionRepository interface {
	// Resolve returns the most specific rule for the venue (VENUE, then
	// ORGANIZATION, then PLATFORM); ErrNotFound when none exists.
	Resolve(ctx context.Context, organizationID, venueID string) (model.CommissionRule, error)
	List(ctx context.Context) ([]model.CommissionRule, error)
	// Upsert writes the rule and its audit row in one transaction; a stale
	// ExpectedVersion returns ErrVersionConflict.
	Upsert(ctx context.Context, params UpsertParams) (model.CommissionRule, error)
	// Delete removes an override and records it; PLATFORM rules are refused
	// with ErrInvalidInput.
	Delete(ctx context.Context, ruleID string, expectedVersion int32, actorID, changeID string) error
}
