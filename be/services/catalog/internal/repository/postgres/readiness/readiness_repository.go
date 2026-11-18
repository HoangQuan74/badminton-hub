package readinesspostgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/kainguyen/badminton-hub/be/services/catalog/internal/storage/postgres/generated/sqlc"
)

type Repository struct{ queries *db.Queries }

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: db.New(pool)}
}

// IdentityCutoverReady reports the verified Identity directory transfer state.
func (r *Repository) IdentityCutoverReady(ctx context.Context) (bool, error) {
	ready, err := r.queries.IdentityCutoverReady(ctx)
	if err != nil {
		return false, fmt.Errorf("read Identity cutover state: %w", err)
	}

	return ready, nil
}
