package test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
)

const tokenTestSecret = "platform-token-test-secret-with-32-characters"

func validClaims() signedToken.Claims {
	return signedToken.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: "user", Issuer: "issuer", Audience: jwt.ClaimStrings{"audience"},
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Second)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
		Authorization: json.RawMessage(`{"scope":"opaque-to-platform"}`),
	}
}

func TestSignedTokenVerifiesTrustDomainAndPreservesOpaqueClaims(t *testing.T) {
	claims := validClaims()
	raw, err := signedToken.Sign(claims, tokenTestSecret)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := signedToken.Parse(raw, tokenTestSecret, "issuer", "audience")
	if err != nil || verified.Subject != "user" || string(verified.Authorization) != string(claims.Authorization) {
		t.Fatalf("verified claims=%+v error=%v", verified, err)
	}
	if _, err := signedToken.Parse(raw, tokenTestSecret, "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestSignedTokenRejectsInvalidCredentialsAndClaims(t *testing.T) {
	tests := []struct {
		name     string
		change   func(*signedToken.Claims)
		issuer   string
		audience string
		key      string
	}{
		{name: "wrong key", key: "another-platform-token-test-secret-with-32-characters"},
		{name: "wrong issuer", issuer: "other-issuer"},
		{name: "wrong audience", audience: "other-audience"},
		{name: "missing expiry", change: func(c *signedToken.Claims) { c.ExpiresAt = nil }},
		{name: "expired", change: func(c *signedToken.Claims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute)) }},
		{name: "future issuance", change: func(c *signedToken.Claims) { c.IssuedAt = jwt.NewNumericDate(time.Now().Add(time.Hour)) }},
		{name: "missing subject", change: func(c *signedToken.Claims) { c.Subject = "" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := validClaims()
			if test.change != nil {
				test.change(&claims)
			}
			raw, err := signedToken.Sign(claims, tokenTestSecret)
			if err != nil {
				t.Fatal(err)
			}
			key, issuer, audience := test.key, test.issuer, test.audience
			if key == "" {
				key = tokenTestSecret
			}
			if issuer == "" {
				issuer = "issuer"
			}
			if audience == "" {
				audience = "audience"
			}
			if _, err := signedToken.Parse(raw, key, issuer, audience); err == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
	if _, err := signedToken.Sign(validClaims(), "short"); err == nil {
		t.Fatal("weak signing key accepted")
	}
	if _, err := signedToken.Parse("not-a-token", "short", "issuer", "audience"); err == nil {
		t.Fatal("weak verification key accepted")
	}
	if _, err := signedToken.Parse("not-a-token", tokenTestSecret, "issuer", "audience"); err == nil {
		t.Fatal("malformed token accepted")
	}
	claims := validClaims()
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(tokenTestSecret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signedToken.Parse(raw, tokenTestSecret, "issuer", "audience"); err == nil {
		t.Fatal("wrong signing algorithm accepted")
	}
}
