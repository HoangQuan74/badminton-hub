package staff

import (
	"context"
	"errors"

	"github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/auth"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/security"
)

type AccountService struct {
	repository     StaffAccountRepository
	authentication *auth.Service
}

func NewAccountService(repository StaffAccountRepository, authentication *auth.Service) *AccountService {
	return &AccountService{repository: repository, authentication: authentication}
}

func (s *AccountService) Login(ctx context.Context, email, password string) (model.Staff, model.TokenPair, error) {
	principal, tokens, err := s.authentication.Login(ctx, auth.LoginInput{Email: email, Password: password})
	if errors.Is(err, identityException.ErrAuthWrongPortal) {
		return model.Staff{}, model.TokenPair{}, identityException.ErrAuthInvalidCredentials
	}
	if err != nil {
		return model.Staff{}, model.TokenPair{}, err
	}

	staff := model.Staff{
		ID:        principal.ID,
		Email:     principal.Email,
		FullName:  principal.FullName,
		Status:    string(principal.Status),
		IsAdmin:   principal.IsAdmin,
		RoleID:    principal.RoleID,
		RoleName:  principal.RoleName,
		CreatedAt: principal.CreatedAt,
	}
	return staff, tokens, nil
}

func (s *AccountService) Refresh(ctx context.Context, refreshToken string) (model.TokenPair, error) {
	tokens, err := s.authentication.Refresh(ctx, refreshToken)
	if errors.Is(err, identityException.ErrAuthWrongPortal) {
		return model.TokenPair{}, identityException.ErrAuthInvalidToken
	}
	return tokens, err
}

func (s *AccountService) Logout(ctx context.Context, refreshToken string) error {
	return s.authentication.Logout(ctx, refreshToken)
}

func (s *AccountService) ChangePassword(ctx context.Context, userID, current, next string) error {
	hash, err := s.repository.GetStaffPasswordHash(ctx, userID)
	if err != nil {
		return err
	}

	if !security.ComparePassword(hash, current) {
		return identityException.ErrAuthInvalidCredentials
	}

	nextHash, err := security.HashPassword(next)
	if err != nil {
		return err
	}

	return s.repository.UpdateStaffPassword(
		ctx,
		userID,
		nextHash,
	)
}
