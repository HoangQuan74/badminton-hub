// Package requestid holds the request and correlation identifiers shared by
// HTTP and gRPC, and the rules for accepting and filling them in.
package requestid

import (
	"strings"

	"github.com/google/uuid"
)

const maxLength = 128

// Metadata is the pair of identifiers that travels with one request.
type Metadata struct {
	RequestID     string
	CorrelationID string
}

// Complete fills in missing identifiers: a new request ID, and a correlation
// ID equal to the request ID.
func Complete(value Metadata) Metadata {
	if value.RequestID == "" {
		value.RequestID = uuid.NewString()
	}
	if value.CorrelationID == "" {
		value.CorrelationID = value.RequestID
	}
	return value
}

// Sanitize returns raw trimmed if it is letters, digits and ._:- up to 128
// characters, and "" otherwise, so untrusted input never reaches the logs.
func Sanitize(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > maxLength {
		return ""
	}
	for _, character := range value {
		if !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || strings.ContainsRune("._:-", character)) {
			return ""
		}
	}
	return value
}
