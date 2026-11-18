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

// ExpireOverdueHoldsOnCourt runs under the court timeline lock so an overdue
// hold never blocks a new block or hold, even before the Cron job runs.
func ExpireOverdueHoldsOnCourt(ctx context.Context, queries *db.Queries, courtID uuid.UUID) error {
	ids, err := queries.ExpireOverdueHoldsForCourt(ctx, courtID)
	if err != nil {
		return fmt.Errorf("expire overdue holds: %w", err)
	}
	return ReleaseExpiredHolds(ctx, queries, ids)
}

// ReleaseExpiredHolds frees the court time of expired holds and audits it.
func ReleaseExpiredHolds(ctx context.Context, queries *db.Queries, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	if err := queries.DeactivateOccupancies(ctx, ids); err != nil {
		return fmt.Errorf("deactivate occupancies: %w", err)
	}
	for _, id := range ids {
		if err := queries.InsertBookingTransition(ctx, db.InsertBookingTransitionParams{
			ID: uuid.New(), BookingID: id, FromStatus: pgtype.Text{String: constant.BookingStatusPendingPayment, Valid: true},
			ToStatus: constant.BookingStatusExpired, ActorType: constant.ActorTypeSystem, Reason: constant.TransitionReasonHoldExpiry,
		}); err != nil {
			return fmt.Errorf("insert expiry transition: %w", err)
		}
	}
	return nil
}
