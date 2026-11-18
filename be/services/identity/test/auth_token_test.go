package identitytest

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	identityAuth "github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/auth"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

func TestAccessTokenRoundTrip(t *testing.T) {
	manager := identityAuth.NewTokenManager("01234567890123456789012345678901", 15*time.Minute, time.Hour)
	token, _, err := manager.NewAccessToken("user-123", authV1.Snapshot{Version: authV1.SnapshotVersion})
	if err != nil {
		t.Fatalf("NewAccessToken() error = %v", err)
	}
	userID, err := manager.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("ParseAccessToken() error = %v", err)
	}
	if userID != "user-123" {
		t.Fatalf("user ID = %q, want user-123", userID)
	}
}

func TestParseAccessTokenRejectsInvalidToken(t *testing.T) {
	manager := identityAuth.NewTokenManager("01234567890123456789012345678901", 15*time.Minute, time.Hour)
	_, err := manager.ParseAccessToken("not-a-token")
	if !errors.Is(err, identityException.ErrAuthInvalidToken) {
		t.Fatalf("error = %v, want identityException.ErrAuthInvalidToken", err)
	}
}

func TestRefreshTokenHash(t *testing.T) {
	manager := identityAuth.NewTokenManager("01234567890123456789012345678901", 15*time.Minute, time.Hour)
	first, firstHash, _, err := manager.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	second, secondHash, _, err := manager.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("refresh tokens must be random")
	}
	if string(firstHash) != string(identityAuth.HashRefreshToken(first)) {
		t.Fatal("first hash mismatch")
	}
	if string(firstHash) == string(secondHash) {
		t.Fatal("different tokens must not share a hash")
	}
}

func TestAccessTokenRejectsMissingAndUnknownSnapshots(t *testing.T) {
	const secret = "01234567890123456789012345678901"
	manager := identityAuth.NewTokenManager(secret, time.Minute, time.Hour)
	for _, snapshot := range []json.RawMessage{nil, json.RawMessage(`{"version":0}`), json.RawMessage(`{"version":999}`)} {
		raw, err := signedToken.Sign(signedToken.Claims{
			RegisteredClaims: jwt.RegisteredClaims{
				Subject: "user", Issuer: authV1.AccessTokenIssuer,
				Audience:  jwt.ClaimStrings{authV1.AccessTokenAudience},
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			},
			Authorization: snapshot,
		}, secret)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := manager.ParseAccessToken(raw); !errors.Is(err, identityException.ErrAuthInvalidToken) {
			t.Fatalf("snapshot %s: got %v, want invalid token", snapshot, err)
		}
	}
}
