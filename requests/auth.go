package requests

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
)

// authenticatorInterf defines methods for validating, issuing, and revoking bearer tokens used by the API.
type authenticatorInterf interface {
	CheckToken(r *http.Request) (string, string, error) // CheckToken validates the bearer token and returns the token and username on success; otherwise errInvalidBearer.
	GenerateToken(username string) (string, error)      // GenerateToken creates a new token for the given username and returns it on success; otherwise returns an error if token creation fails.
	RevokeToken(token string) error                     // RevokeToken invalidates a token and returns nil on success; otherwise returns errTokenNotFound if the token was not present.
}

// checkAuth validates the bearer token and returns the username.
// On failure, it writes the standard 401 JSON and returns ("", false).
func checkAuth(a authenticatorInterf, w http.ResponseWriter, r *http.Request) (string, bool) {
	_, username, err := a.CheckToken(r)
	if err != nil {
		setBasicResponseHeaders(w)
		writeErrorResponse(w, http.StatusUnauthorized, fmt.Errorf("missing or invalid bearer token"), "check token failed")
		return "", false
	}
	return username, true
}

// handleLogin handles POST /auth
// Enforces exact JSON body shape {"username":"..."}
// Rejects whitespace-only usernames
// Returns {"token":"..."} on success
func (rh *RequestHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)
	// Decode into a raw object so we can enforce key casing and forbid additional properties precisely
	var raw map[string]json.RawMessage
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&raw); err != nil || raw == nil || len(raw) == 0 {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("no username in request body"), "handleLogin: no username in request body")
		return
	}
	usernameBytes, ok := raw["username"]
	if !ok || len(raw) != 1 {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("no username in request body"), "handleLogin: no username in request body")
		return
	}
	var username string
	if err := json.Unmarshal(usernameBytes, &username); err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("no username in request body"), "handleLogin: no username in request body")
		return
	}
	if strings.TrimSpace(username) == "" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("no username in request body"), "handleLogin: no username in request body")
		return
	}

	// Issue a new bearer token for the username
	tok, err := rh.auth.GenerateToken(username)
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("generate token failed: username %s", username))
		return
	}
	if err := json.NewEncoder(w).Encode(tokenResponse{Token: tok}); err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("handleLogin: error encoding token response: %v", err))
	}
}

// handleLogout handles DELETE /auth
// Requires a valid Bearer token and revokes it on success
func (rh *RequestHandler) handleLogout(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)
	// Validate and extract token once
	tok, _, err := rh.auth.CheckToken(r)
	if err != nil {
		writeErrorResponse(w, http.StatusUnauthorized, fmt.Errorf("missing or invalid bearer token"), "handleLogout: check token failed")
		return
	}
	if err := rh.auth.RevokeToken(tok); err != nil {
		// Treat unknown/missing token as unauthorized
		writeErrorResponse(w, http.StatusUnauthorized, fmt.Errorf("missing or invalid bearer token"), "handleLogout: revoke token failed")
		return
	}
	slog.Info("token revoked", "token", tok)
	w.WriteHeader(http.StatusNoContent)
}
