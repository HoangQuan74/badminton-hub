package helper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	db "github.com/kainguyen/badminton-hub/be/services/identity/internal/storage/postgres/generated/sqlc"
)

// LoadAuthorizationSource uses the caller's pool or transaction-bound queries.
func LoadAuthorizationSource(ctx context.Context, queries *db.Queries, principalID string) (model.AuthorizationSource, error) {
	id, err := uuid.Parse(principalID)
	if err != nil {
		return model.AuthorizationSource{}, identityException.ErrAuthUserNotFound
	}

	// A single statement supplies a consistent view of account, membership and permission state.
	row, err := queries.GetAuthorizationSource(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AuthorizationSource{}, identityException.ErrAuthUserNotFound
	}
	if err != nil {
		return model.AuthorizationSource{}, fmt.Errorf("get authorization source: %w", err)
	}

	result := model.AuthorizationSource{
		Status:   row.Status,
		IsAdmin:  row.IsAdmin,
		RoleName: row.RoleName,
	}
	if err := json.Unmarshal([]byte(row.Memberships), &result.Memberships); err != nil {
		return model.AuthorizationSource{}, fmt.Errorf("decode authorization memberships: %w", err)
	}
	if err := json.Unmarshal([]byte(row.Permissions), &result.Permissions); err != nil {
		return model.AuthorizationSource{}, fmt.Errorf("decode authorization permissions: %w", err)
	}

	return result, nil
}
