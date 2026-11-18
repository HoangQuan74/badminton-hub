package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

type TokenManager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

func NewTokenManager(secret string, accessTTL, refreshTTL time.Duration) *TokenManager {
	return &TokenManager{
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		now:        time.Now,
	}
}

func (m *TokenManager) NewAccessToken(userID string, snapshot authV1.Snapshot) (string, time.Time, error) {
	// Refuse incomplete claims instead of issuing a token that needs remote introspection.
	if snapshot.Version != authV1.SnapshotVersion {
		return "", time.Time{}, identityException.ErrAuthInvalidInput
	}

	// Build the access token claims and expiry.
	now := m.now().UTC()
	expiresAt := now.Add(m.accessTTL)
	registered := jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    authV1.AccessTokenIssuer,
		Audience:  jwt.ClaimStrings{authV1.AccessTokenAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}

	// Sign the access token with the configured secret.
	authorization, err := json.Marshal(snapshot)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("encode authorization snapshot: %w", err)
	}

	claims := signedToken.Claims{RegisteredClaims: registered, Authorization: authorization}
	token, err := signedToken.Sign(claims, string(m.secret))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}

	return token, expiresAt, nil
}

func (m *TokenManager) ParseAccessToken(raw string) (string, error) {
	claims, err := signedToken.Parse(raw, string(m.secret), authV1.AccessTokenIssuer, authV1.AccessTokenAudience)
	if err != nil {
		return "", identityException.ErrAuthInvalidToken
	}

	var snapshot authV1.Snapshot
	if err := json.Unmarshal(claims.Authorization, &snapshot); err != nil || snapshot.Version != authV1.SnapshotVersion {
		return "", identityException.ErrAuthInvalidToken
	}

	return claims.Subject, nil
}

func (m *TokenManager) NewRefreshToken() (raw string, hash []byte, expiresAt time.Time, err error) {
	// Generate cryptographically secure random token bytes.
	buffer := make([]byte, 32)
	if _, err = rand.Read(buffer); err != nil {
		return "", nil, time.Time{}, fmt.Errorf("generate refresh token: %w", err)
	}

	// Encode the token and derive the hash stored in PostgreSQL.
	raw = base64.RawURLEncoding.EncodeToString(buffer)
	hash = HashRefreshToken(raw)
	return raw, hash, m.now().UTC().Add(m.refreshTTL), nil
}

// NewSession prepares the token pair and its hashed persistence model.
// The calling service decides eligibility and when to persist the session.
func (m *TokenManager) NewSession(userID string, snapshot authV1.Snapshot) (model.TokenPair, model.Session, error) {
	// Issue the access token for the admitted account.
	access, accessExpiry, err := m.NewAccessToken(userID, snapshot)
	if err != nil {
		return model.TokenPair{}, model.Session{}, err
	}

	// Generate refresh material once for both the response and storage model.
	raw, hash, refreshExpiry, err := m.NewRefreshToken()
	if err != nil {
		return model.TokenPair{}, model.Session{}, err
	}

	pair := model.TokenPair{
		AccessToken:      access,
		RefreshToken:     raw,
		AccessExpiresAt:  accessExpiry,
		RefreshExpiresAt: refreshExpiry,
	}
	session := model.Session{
		ID:        uuid.NewString(),
		UserID:    userID,
		TokenHash: hash,
		ExpiresAt: refreshExpiry,
	}
	return pair, session, nil
}

func HashRefreshToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
