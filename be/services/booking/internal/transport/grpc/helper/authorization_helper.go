package helper

import (
	"context"
	"encoding/json"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrAuthenticationRequired = status.Error(codes.Unauthenticated, "authentication required")
	ErrInvalidCredentials     = status.Error(codes.Unauthenticated, "invalid credentials")
)

type TenantAuthorizer interface {
	RequireTenantActor(ctx context.Context) (model.Actor, error)
}

type Authorizer struct{}

func NewAuthorizer() *Authorizer { return &Authorizer{} }

// RequireTenantActor accepts only User Gateway context with a current snapshot.
func (*Authorizer) RequireTenantActor(ctx context.Context) (model.Actor, error) {
	claims, ok := authcontext.FromContext(ctx)
	if !ok {
		return model.Actor{}, ErrAuthenticationRequired
	}
	if claims.Issuer != platformService.UserGateway {
		return model.Actor{}, ErrInvalidCredentials
	}
	var snapshot authV1.Snapshot
	if err := json.Unmarshal(claims.Authorization, &snapshot); err != nil || snapshot.Version != authV1.SnapshotVersion {
		return model.Actor{}, ErrInvalidCredentials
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

// RequireCustomer accepts any signed-in non-admin user from the User Gateway.
func (a *Authorizer) RequireCustomer(ctx context.Context) (model.Actor, error) {
	actor, err := a.RequireTenantActor(ctx)
	if err != nil {
		return model.Actor{}, err
	}
	if actor.IsAdmin {
		return model.Actor{}, status.Error(codes.PermissionDenied, "customer account required")
	}
	return actor, nil
}

// RequireAdmin accepts only Admin Gateway context whose snapshot is a
// platform admin's.
func (*Authorizer) RequireAdmin(ctx context.Context) (model.Actor, error) {
	claims, ok := authcontext.FromContext(ctx)
	if !ok {
		return model.Actor{}, ErrAuthenticationRequired
	}
	if claims.Issuer != platformService.AdminGateway {
		return model.Actor{}, ErrInvalidCredentials
	}
	var snapshot authV1.Snapshot
	if err := json.Unmarshal(claims.Authorization, &snapshot); err != nil || snapshot.Version != authV1.SnapshotVersion {
		return model.Actor{}, ErrInvalidCredentials
	}
	if !snapshot.IsAdmin || claims.Subject == "" {
		return model.Actor{}, status.Error(codes.PermissionDenied, "platform admin required")
	}
	return model.Actor{ID: claims.Subject, IsAdmin: true}, nil
}

// RequireGateway accepts public reads relayed by the User Gateway.
func (*Authorizer) RequireGateway(ctx context.Context) error {
	claims, ok := authcontext.FromContext(ctx)
	if !ok {
		return ErrAuthenticationRequired
	}
	if claims.Issuer != platformService.UserGateway {
		return ErrInvalidCredentials
	}
	return nil
}

// RequireServiceCaller accepts only context signed by the named service.
func (*Authorizer) RequireServiceCaller(ctx context.Context, service string) error {
	claims, ok := authcontext.FromContext(ctx)
	if !ok {
		return ErrAuthenticationRequired
	}
	if claims.Issuer != service {
		return status.Error(codes.PermissionDenied, "service caller is not allowed")
	}
	return nil
}
