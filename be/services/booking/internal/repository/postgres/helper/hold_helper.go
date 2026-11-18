// Package helper holds PostgreSQL steps shared by Booking repositories.
package helper

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	db "github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/generated/sqlc"
)

// ExpiredHold is a booking that just expired and the status it left.
type ExpiredHold struct {
	ID         uuid.UUID
	FromStatus string
}

// ExpireOverdueHoldsOnCourt runs under the court timeline lock so an overdue
// hold never blocks a new block or hold, even before the Cron job runs.
func ExpireOverdueHoldsOnCourt(ctx context.Context, queries *db.Queries, courtID uuid.UUID) error {
	rows, err := queries.ExpireOverdueHoldsForCourt(ctx, courtID)
	if err != nil {
		return fmt.Errorf("expire overdue holds: %w", err)
	}
	expired := make([]ExpiredHold, 0, len(rows))
	for _, row := range rows {
		expired = append(expired, ExpiredHold{ID: row.ID, FromStatus: row.FromStatus})
	}
	return ReleaseExpiredHolds(ctx, queries, expired)
}

// ReleaseExpiredHolds frees the court time of expired holds and audits it.
func ReleaseExpiredHolds(ctx context.Context, queries *db.Queries, expired []ExpiredHold) error {
	if len(expired) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(expired))
	for _, item := range expired {
		ids = append(ids, item.ID)
	}
	if err := queries.DeactivateOccupancies(ctx, ids); err != nil {
		return fmt.Errorf("deactivate occupancies: %w", err)
	}
	for _, item := range expired {
		if err := queries.InsertBookingTransition(ctx, db.InsertBookingTransitionParams{
			ID: uuid.New(), BookingID: item.ID, FromStatus: pgtype.Text{String: item.FromStatus, Valid: true},
			ToStatus: constant.BookingStatusExpired, ActorType: constant.ActorTypeSystem, Reason: constant.TransitionReasonHoldExpiry,
		}); err != nil {
			return fmt.Errorf("insert expiry transition: %w", err)
		}
	}
	return nil
}
