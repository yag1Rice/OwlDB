package requests

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// uri is used in responses that return a URI
type uri struct {
	Uri string `json:"uri"` // Uri is the URI of the resource
}

// tokenResponse is returned by POST /auth
type tokenResponse struct {
	Token string `json:"token"` // Token is the authentication token
}

// patchResult is the response returned by PATCH document
type patchResult struct {
	Uri         string `json:"uri"`         // Uri is the full path of the patched document
	PatchFailed bool   `json:"patchFailed"` // PatchFailed is true if any operation failed and no changes were committed
	Message     string `json:"message"`     // Message provides success or failure details
}

// Writes an error response with the given status code and error message back to the client
func writeErrorResponse(w http.ResponseWriter, code int, err error, slogMessage string) {
	slog.Error(slogMessage)
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(err.Error()); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}

// writeServerErrorResponse writes a 500 Internal Server Error with a log entry
func writeServerErrorResponse(w http.ResponseWriter, slogMessage string) {
	slog.Error(slogMessage)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
