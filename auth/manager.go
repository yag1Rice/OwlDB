// Package auth provides bearer-token authentication and authorization helpers
// for OwlDB. It issues tokens (default TTL 1h), validates Authorization
// headers, supports installation of static tokens (24h TTL), and is safe for
// concurrent use.
package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Lifespan for newly issued tokens (1 hour)
const defaultTokenTTL = time.Hour

// session stores the username and expiration for a token
type session struct {
	username  string    // associated user
	expiresAt time.Time // expiration time
}

// Manager manages bearer tokens and validates requests.
type Manager struct {
	sessions sync.Map         // token -> session using sync.Map for concurrent access
	tokenTTL time.Duration    // ttl for newly generated tokens
	now      func() time.Time // time source (overridable for tests)
}

// jsonMarshal is a package-level indirection for json.Marshal to enable test injection.
var jsonMarshal = json.Marshal

var (
	errInvalidBearer = errors.New("missing or invalid bearer token") // errInvalidBearer is returned when an Authorization header is missing or malformed.
	errTokenNotFound = errors.New("token not found or not deleted")  // errTokenNotFound is returned when attempting to revoke a token that does not exist.
)

// NewManager constructs a Manager. If ttl is 0, the default token TTL (1h) is used.
func NewManager(ttl time.Duration, now func() time.Time) *Manager {
	// If the TTL is 0, use the default token TTL
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	if now == nil {
		now = time.Now
	}
	return &Manager{
		tokenTTL: ttl,
		now:      now,
	}
}

// NewDefaultManager constructs a Manager using default TTL and time source.
func NewDefaultManager() *Manager {
	return NewManager(0, nil)
}

// InstallStaticTokens installs username->token pairs (from -t). Each token is given a 24h expiration.
func (m *Manager) InstallStaticTokens(usernameToToken map[string]string) {
	expiresAt := m.now().Add(24 * time.Hour)
	for username, token := range usernameToToken {
		if token == "" || username == "" {
			continue
		}
		m.sessions.Store(token, session{username: username, expiresAt: expiresAt})
	}
}

// GenerateToken creates and stores a new token for the given user that expires after the manager's TTL.
func (m *Manager) GenerateToken(username string) (string, error) {
	token, err := generateToken()
	if err != nil {
		slog.Error("generate token failed", "username", username, "error", err)
		return "", err
	}
	expires := m.now().Add(m.tokenTTL)
	m.sessions.Store(token, session{username: username, expiresAt: expires})
	return token, nil
}

// RevokeToken invalidates a token. Returns errTokenNotFound if it was not present.
func (m *Manager) RevokeToken(token string) error {
	// Atomically delete to ensure only one successful revocation
	if v, loaded := m.sessions.LoadAndDelete(token); loaded && v != nil {
		return nil
	}
	slog.Error("revoke token failed: not found")
	return errTokenNotFound
}

// CheckToken validates the Authorization: Bearer header and enforces that the
// token exists and is unexpired (1h default; static tokens 24h). It returns the
// token and username on success; otherwise errInvalidBearer. Callers typically bypass
// auth for OPTIONS requests and POST /auth.
func (m *Manager) CheckToken(r *http.Request) (string, string, error) {
	raw := r.Header.Get("Authorization")
	// Parse the bearer header
	tok, ok := parseBearerHeader(raw)
	if !ok {
		slog.Error("authorization header invalid")
		return "", "", errInvalidBearer
	}
	// Load the token from the sessions map
	v, exists := m.sessions.Load(tok)
	if !exists {
		slog.Error("token not found")
		return "", "", errInvalidBearer
	}
	// Type assert the value to a session
	sess, ok := v.(session)
	if !ok {
		slog.Error("session type assertion failed")
		return "", "", errInvalidBearer
	}
	// Check if the token has expired
	if !m.now().Before(sess.expiresAt) {
		slog.Error("token expired; revoking")
		// Revoke the token
		_ = m.RevokeToken(tok)
		return "", "", errInvalidBearer
	}
	// Return the token and username
	return tok, sess.username, nil
}

// dumpSessionsJSON returns a JSON string describing current sessions for debugging.
func (m *Manager) dumpSessionsJSON() string {
	// Define the session output structure
	type sessOut struct {
		Username  string `json:"username"`  // associated user
		ExpiresAt string `json:"expiresAt"` // expiration time
	}
	// Create a map to store the sessions
	out := make(map[string]sessOut)
	// Range over the sessions map
	m.sessions.Range(func(key, value any) bool {
		// Type assert the key to a string
		tok, ok := key.(string)
		// If the key is not a string, return true
		if !ok {
			return true
		}
		s, ok := value.(session)
		if !ok {
			return true
		}
		out[tok] = sessOut{Username: s.username, ExpiresAt: s.expiresAt.Format(time.RFC3339Nano)}
		return true
	})
	// Marshal the sessions map to JSON
	b, err := jsonMarshal(out)
	if err != nil {
		slog.Error("failed to marshal sessions dump", "error", err)
		return "{}"
	}
	return string(b)
}
