package helper

import (
	"context"
	"encoding/json"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

type TenantAuthorizer interface {
	RequireTenantActor(ctx context.Context) (model.Actor, error)
}

type Authorizer struct{}

func NewAuthorizer() *Authorizer { return &Authorizer{} }

func (*Authorizer) RequireTenantActor(ctx context.Context) (model.Actor, error) {
	claims, ok := authcontext.FromContext(ctx)
	if !ok {
		return model.Actor{}, catalogException.ErrGRPCAuthenticationRequired
	}

	var snapshot authV1.Snapshot
	if err := json.Unmarshal(claims.Authorization, &snapshot); err != nil || snapshot.Version != authV1.SnapshotVersion {
		return model.Actor{}, catalogException.ErrGRPCInvalidCredentials
	}

	actor := model.Actor{ID: claims.Subject, IsAdmin: snapshot.IsAdmin}
	for _, scope := range snapshot.VenueScopes {
		actor.VenueScopes = append(actor.VenueScopes, model.VenueScope{
			OrganizationID: scope.OrganizationID,
			VenueID:        scope.VenueID,
			Role:           scope.Role,
		})
	}

	return actor, nil
}
