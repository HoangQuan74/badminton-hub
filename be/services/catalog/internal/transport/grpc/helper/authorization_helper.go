package helper

import (
	"context"
	"encoding/json"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

type TenantAuthorizer interface {
	RequireTenantActor(ctx context.Context) (model.Actor, error)
}

type ServiceAuthorizer interface {
	RequireServiceCaller(ctx context.Context, service string) error
}

type Authorizer struct{}

func NewAuthorizer() *Authorizer { return &Authorizer{} }

// RequireTenantActor accepts only end-user context signed by the User Gateway;
// a service-signed context can never act as a tenant user.
func (*Authorizer) RequireTenantActor(ctx context.Context) (model.Actor, error) {
	claims, ok := authcontext.FromContext(ctx)
	if !ok {
		return model.Actor{}, catalogException.ErrGRPCAuthenticationRequired
	}
	if claims.Issuer != platformService.UserGateway {
		return model.Actor{}, catalogException.ErrGRPCInvalidCredentials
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

// RequireServiceCaller accepts only context signed by the named service.
func (*Authorizer) RequireServiceCaller(ctx context.Context, service string) error {
	claims, ok := authcontext.FromContext(ctx)
	if !ok {
		return catalogException.ErrGRPCAuthenticationRequired
	}
	if claims.Issuer != service {
		return catalogException.MapScheduleError(catalogException.ErrServiceCallerForbidden)
	}
	return nil
}
