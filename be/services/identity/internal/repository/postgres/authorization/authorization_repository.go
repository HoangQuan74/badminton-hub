package authorizationpostgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	authorizationDomain "github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/authorization"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	postgresHelper "github.com/kainguyen/badminton-hub/be/services/identity/internal/repository/postgres/helper"
	db "github.com/kainguyen/badminton-hub/be/services/identity/internal/storage/postgres/generated/sqlc"
)

type Repository struct {
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: db.New(pool)}
}

func (r *Repository) GetAuthorizationSource(ctx context.Context, principalID string) (model.AuthorizationSource, error) {
	return postgresHelper.LoadAuthorizationSource(ctx, r.queries, principalID)
}

var _ authorizationDomain.AuthorizationRepository = (*Repository)(nil)
