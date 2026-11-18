// Package token provides JWT signing and verification without owning access policy.
package token

import (
	"encoding/json"
	"errors"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidToken   = errors.New("invalid signed token")
	ErrSecretTooShort = errors.New("signing secret must contain at least 32 characters")
)

type Claims struct {
	jwt.RegisteredClaims
	Authorization json.RawMessage `json:"authorization,omitempty"`
}

func Sign(claims Claims, secret string) (string, error) {
	if len(secret) < 32 {
		return "", ErrSecretTooShort
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

// Parse requires expiry and restricts the signature algorithm and optional trust domain.
func Parse(raw, secret, issuer, audience string) (Claims, error) {
	if len(secret) < 32 {
		return Claims{}, ErrSecretTooShort
	}

	options := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	}
	if issuer != "" {
		options = append(options, jwt.WithIssuer(issuer))
	}
	if audience != "" {
		options = append(options, jwt.WithAudience(audience))
	}

	var claims Claims
	value, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	}, options...)
	if err != nil || !value.Valid || claims.Subject == "" {
		return Claims{}, ErrInvalidToken
	}

	return claims, nil
}
