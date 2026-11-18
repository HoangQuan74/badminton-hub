package authorization

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
)

type AuthorizationRepository interface {
	GetAuthorizationSource(ctx context.Context, principalID string) (model.AuthorizationSource, error)
}
