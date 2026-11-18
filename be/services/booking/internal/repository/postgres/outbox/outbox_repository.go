package outboxpostgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	db "github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/generated/sqlc"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/storage/postgres/transaction"
)

const maxErrorLength = 1000

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// RelayBatch locks up to batchSize pending rows with SKIP LOCKED so several
// Booking replicas never publish the same row concurrently.
func (r *Repository) RelayBatch(ctx context.Context, batchSize int32, publish func(context.Context, []model.OutboxMessage) error) (int, error) {
	count := 0
	var publishErr error
	err := transaction.WithinTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		rows, err := queries.ClaimBookingOutboxEvents(ctx, batchSize)
		if err != nil {
			return fmt.Errorf("claim outbox events: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}

		ids := make([]uuid.UUID, 0, len(rows))
		messages := make([]model.OutboxMessage, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
			messages = append(messages, model.OutboxMessage{
				ID:        row.ID.String(),
				Topic:     row.Topic,
				Key:       row.MessageKey,
				EventType: row.EventType,
				Payload:   row.Payload,
				Attempts:  row.Attempts,
			})
		}

		if publishErr = publish(ctx, messages); publishErr != nil {
			message := publishErr.Error()
			if len(message) > maxErrorLength {
				message = message[:maxErrorLength]
			}
			return queries.MarkBookingOutboxEventsFailed(ctx, db.MarkBookingOutboxEventsFailedParams{
				Ids:       ids,
				LastError: pgtype.Text{String: message, Valid: true},
			})
		}

		if err := queries.MarkBookingOutboxEventsPublished(ctx, ids); err != nil {
			return fmt.Errorf("mark outbox events published: %w", err)
		}
		count = len(rows)
		return nil
	})
	if err != nil {
		return 0, err
	}
	if publishErr != nil {
		return 0, fmt.Errorf("publish outbox events: %w", publishErr)
	}
	return count, nil
}
