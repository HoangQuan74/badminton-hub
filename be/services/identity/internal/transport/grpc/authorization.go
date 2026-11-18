package grpc

import (
	"context"
	"errors"

	"github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/auth"
	staffDomain "github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/staff"
	tenantDomain "github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/tenant"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	model "github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
)

type Authorizer struct {
	tokens *auth.TokenManager
	staff  *staffDomain.Service
}

func NewAuthorizer(tokens *auth.TokenManager, staff *staffDomain.Service) *Authorizer {
	return &Authorizer{
		tokens: tokens,
		staff:  staff,
	}
}

// AuthorizeAdmin verifies current administrative access through the Staff domain.
func (a *Authorizer) AuthorizeAdmin(ctx context.Context, accessToken string) error {
	_, err := a.RequireAdmin(ctx, accessToken)
	return err
}

func (a *Authorizer) RequireAdmin(ctx context.Context, accessToken string) (model.Staff, error) {
	staffID, err := a.tokens.ParseAccessToken(accessToken)
	if err != nil {
		return model.Staff{}, identityException.ErrAuthInvalidToken
	}

	return a.staff.RequireAdmin(ctx, staffID)
}

// RequireTenantActor derives identity from the verified token and the current user record.
func RequireTenantActor(ctx context.Context, authentication *auth.Service, token string, ownerOnly bool) (string, error) {
	id, err := authentication.ParseAccessToken(token)
	if err != nil {
		return "", identityException.ErrGRPCInvalidCredentials
	}

	user, err := authentication.GetPrincipal(ctx, id)
	if err != nil {
		if err == identityException.ErrAuthUserNotFound {
			return "", identityException.ErrGRPCInvalidCredentials
		}

		return "", identityException.ErrGRPCIdentityUnavailable
	}

	err = tenantDomain.ValidatePortalActor(user, ownerOnly)
	if errors.Is(err, identityException.ErrTenantOwnerRequired) {
		return "", identityException.ErrGRPCTenantOwnerRequired
	}
	if err != nil {
		return "", identityException.ErrGRPCTenantAccessDenied
	}

	return user.ID, nil
}
