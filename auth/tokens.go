package auth

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
)

// randRead is a package-level indirection for rand.Read to enable testing error paths.
var randRead = rand.Read

// generateToken returns a random token with 128 bits of entropy
func generateToken() (string, error) {
	var token [16]byte
	_, err := randRead(token[:])
	if err != nil {
		return "", err
	}
	// Make base 64 without padding
	return base64.RawURLEncoding.EncodeToString(token[:]), nil
}

// parseBearerHeader parses an Authorization header of the form:
// "Bearer <token>"
// Returns token and true on success
func parseBearerHeader(header string) (string, bool) {
	if header == "" {
		return "", false
	}
	// Case-insensitive Bearer; trim spaces
	const prefix = "bearer "
	lower := strings.ToLower(header)
	if !strings.HasPrefix(lower, prefix) {
		return "", false
	}
	// Keep original casing of token, slice using length of the lower-cased prefix
	return strings.TrimSpace(header[len(prefix):]), true
}
