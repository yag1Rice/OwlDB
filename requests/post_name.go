package requests

import (
	"crypto/rand"
	"encoding/base64"
)

// generateName returns a random name with 128 bits of entropy
func generateName() (string, error) {
	var token [16]byte
	_, err := rand.Read(token[:])
	if err != nil {
		return "", err
	}
	// Make base 64 without padding
	return base64.RawURLEncoding.EncodeToString(token[:]), nil
}
