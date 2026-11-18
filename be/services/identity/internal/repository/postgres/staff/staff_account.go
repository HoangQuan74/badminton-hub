package staffpostgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	db "github.com/kainguyen/badminton-hub/be/services/identity/internal/storage/postgres/generated/sqlc"
)

func (r *Repository) GetStaffPasswordHash(ctx context.Context, rawID string) (string, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return "", identityException.ErrAuthUserNotFound
	}

	hash, err := r.queries.GetStaffPasswordHash(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", identityException.ErrAuthUserNotFound
	}

	return hash, err
}

func (r *Repository) UpdateStaffPassword(ctx context.Context, rawID, hash string) error {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return identityException.ErrAuthUserNotFound
	}

	return r.queries.UpdateStaffPassword(ctx, db.UpdateStaffPasswordParams{
		ID:           id,
		PasswordHash: hash,
	})
}
