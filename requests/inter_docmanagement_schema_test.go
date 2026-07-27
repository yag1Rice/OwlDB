package requests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/RICE-COMP318-FALL25/owldb-p1group19/sse"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/storage"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/validator"
)

// Helper to write a temporary schema file for testing
func writeTempSchemaFile(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "schema-*.json")
	if err != nil {
		t.Fatalf("failed to create temp schema: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("failed to write temp schema: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("failed to close temp schema: %v", err)
	}
	return f.Name()
}

// Helper to create a RequestHandler with a schema validator for testing with HTTP
func newSchemaBackedHandler(t *testing.T, schemaJSON string) http.Handler {
	t.Helper()
	path := writeTempSchemaFile(t, schemaJSON)
	schVal, err := validator.NewValidator(path)
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}
	collectionFactory := func() storage.DBIndex[string, storage.Collection] { //Creating factory functions for collections
		return newMockIndex[string, storage.Collection]()
	}
	documentFactory := func() storage.DBIndex[string, storage.Document] { //Creating factory functions for documents
		return newMockIndex[string, storage.Document]()
	}
	pubSub := sse.NewPubSubManager()
	reg := storage.NewRegistry(collectionFactory, documentFactory, nil, nil, pubSub) // Note: docSchemaValidator & docPatcher used for PATCH only
	rh := NewRequestHandler(reg, newMockAuthenticator(false), schVal, pubSub)        //Creating a new RequestHandler
	return New(rh)
}

// Test creating documents with schema validation via HTTP
func TestHandlePutDocument_WithSchema_HTTP(t *testing.T) {
	schemaJSON := `{
        "type": "object",
        "properties": {"name": {"type": "string"}},
        "required": ["name"],
        "additionalProperties": false
    }`
	handler := newSchemaBackedHandler(t, schemaJSON)

	// Create DB
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/v1/mydb", nil))

	tests := []struct {
		name         string
		path         string
		body         string
		contentType  string
		wantStatus   int
		wantContains string
	}{
		{
			name:        "valid document returns 201",
			path:        "/v1/mydb/doc1",
			body:        `{"name":"ok"}`,
			contentType: "application/json",
			wantStatus:  http.StatusCreated,
		},
		{
			name:         "invalid JSON returns 400",
			path:         "/v1/mydb/doc2",
			body:         "{",
			contentType:  "application/json",
			wantStatus:   http.StatusBadRequest,
			wantContains: "invalid JSON",
		},
		{
			name:         "schema violation returns 400",
			path:         "/v1/mydb/doc3",
			body:         `{"wrong":1}`,
			contentType:  "application/json",
			wantStatus:   http.StatusBadRequest,
			wantContains: "schema validation failed",
		},
		{
			name:         "additional properties not allowed",
			path:         "/v1/mydb/doc4",
			body:         `{"name":"ok","extra":true}`,
			contentType:  "application/json",
			wantStatus:   http.StatusBadRequest,
			wantContains: "schema validation failed",
		},
	}

	for _, tt := range tests { // Loop through test cases
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, tt.path, strings.NewReader(tt.body))
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d; body=%s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if tt.wantContains != "" && !strings.Contains(rr.Body.String(), tt.wantContains) {
				t.Fatalf("response body %q does not contain %q", rr.Body.String(), tt.wantContains)
			}
		})
	}
}
