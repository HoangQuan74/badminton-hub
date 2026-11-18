package realtimegrpc

import (
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

// ValidateAccessToken verifies an Identity access token signed with the shared secret.
func ValidateAccessToken(raw string, secret []byte) bool {
	_, err := signedToken.Parse(raw, string(secret), authV1.AccessTokenIssuer, authV1.AccessTokenAudience)
	return err == nil
}
