package requests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Mock Datastore to simulate database operations
type mockDatastore struct {
	PutCollectionFunc    func(string, []string) (int, error)                               // Function to mock PutCollection
	DeleteCollectionFunc func(string, []string) (int, error)                               // Function to mock DeleteCollection
	GetCollectionFunc    func(string, []string, []string) ([]byte, int, error)             // Function to mock GetCollection
	GetDatabaseFunc      func(string, []string) ([]byte, int, error)                       // Function to mock GetDatabase
	PutDatabaseFunc      func(string) (int, error)                                         // Function to mock PutDatabase
	DeleteDatabaseFunc   func(string) (int, error)                                         // Function to mock DeleteDatabase
	PutDocumentFunc      func(string, []string, []byte, string, string) (int, error)       // Function to mock PutDocument
	DeleteDocumentFunc   func(string, []string) (int, error)                               // Function to mock DeleteDocument
	PatchDocumentFunc    func(string, []string, []byte, string) (bool, string, int, error) // Function to mock PatchDocument
	GetDocumentFunc      func(string, []string) ([]byte, int, error)                       // Function to mock GetDocument
}

// Implementing the Datastore interface methods

// Function to mock PutCollection
func (m *mockDatastore) PutCollection(db string, p []string) (int, error) {
	return m.PutCollectionFunc(db, p)
}

// Function to mock DeleteCollection
func (m *mockDatastore) DeleteCollection(db string, p []string) (int, error) {
	return m.DeleteCollectionFunc(db, p)
}

// Function to mock GetCollection
func (m *mockDatastore) GetCollection(db string, p []string, q []string) ([]byte, int, error) {
	return m.GetCollectionFunc(db, p, q)
}

// Function to mock GetDatabase
func (m *mockDatastore) GetDatabase(db string, q []string) ([]byte, int, error) {
	return m.GetDatabaseFunc(db, q)
}

// Function to mock PutDatabase
func (m *mockDatastore) PutDatabase(db string) (int, error) {
	return m.PutDatabaseFunc(db)
}

// Function to mock DeleteDatabase
func (m *mockDatastore) DeleteDatabase(db string) (int, error) {
	return m.DeleteDatabaseFunc(db)
}

// Function to mock PutDocument
func (m *mockDatastore) PutDocument(db string, path []string, body []byte, username, mode string) (int, error) {
	return m.PutDocumentFunc(db, path, body, username, mode)
}

// Function to mock DeleteDocument
func (m *mockDatastore) DeleteDocument(db string, path []string) (int, error) {
	return m.DeleteDocumentFunc(db, path)
}

// Function to mock PatchDocument
func (m *mockDatastore) PatchDocument(dbName string, documentPath []string, patches []byte, username string) (patchFailed bool, message string, status int, err error) {
	return m.PatchDocumentFunc(dbName, documentPath, patches, username)
}

// Function to mock GetDocument
func (m *mockDatastore) GetDocument(db string, path []string) ([]byte, int, error) {
	return m.GetDocumentFunc(db, path)
}

// Mock Authenticator that can be configured to succeed or fail
type mockAuthenticator struct {
	shouldFail bool // If true, authentication will fail
}

// CheckToken checks if the token is valid and returns an error if it should fail
func (a mockAuthenticator) CheckToken(r *http.Request) (string, string, error) {
	if a.shouldFail {
		slog.Error("Authentication failed")
		return "", "", fmt.Errorf("unauthorized")
	}
	return "mockToken123", "mockUserName", nil
}

func (a mockAuthenticator) GenerateToken(username string) (string, error) { return "mockToken123", nil } // always succeeds token generation
func (a mockAuthenticator) RevokeToken(token string) error                { return nil }                 // always succeeds revocation

// mockAuthenticator creates a mock authenticator for testing.
func newMockAuthenticator(shouldFail bool) mockAuthenticator {
	return mockAuthenticator{shouldFail: shouldFail}
}

// mockValidator is a test-only implementation of requests.Validator that always succeeds
type mockValidator struct {
	shouldFail bool // If true, validation will fail
}

// ValidateData checks if the data is valid JSON and returns an error if it should fail
func (v mockValidator) ValidateData(data []byte) error {
	if v.shouldFail {
		slog.Error("Validation failed")
		return fmt.Errorf("invalid data")
	}
	return nil
}

// newMockValidator creates a mock validator for testing.
func newMockValidator(shouldFail bool) mockValidator {
	return mockValidator{shouldFail: shouldFail}
}

// Helper function to create a new HTTP request with path parameters and headers for databases
func makeDBRequest(method, path string, body io.Reader, mode string, interval string, jsonbool bool) *http.Request {
	req := httptest.NewRequest(method, path, body)
	// req.SetPathValue("database", "testdb")             // Set a test database name
	// req.Header.Set("Authorization", "Bearer token123") // Set a test authorization header
	if jsonbool {
		req.Header.Set("Content-Type", "application/json")
	}
	q := req.URL.Query() // Add query parameters if needed
	q.Set("interval", interval)
	req.URL.RawQuery = q.Encode()
	return req
}

// Helper function to create a new HTTP request with path parameters and headers for documents
func makeDocRequest(method, path string, body io.Reader, mode string, interval string) *http.Request {
	req := httptest.NewRequest(method, path, body)
	// req.SetPathValue("database", "testdb") // Set a test database name
	// req.SetPathValue("path", "doc")        // Set a test document path
	// req.Header.Set("Authorization", "Bearer token123")
	req.Header.Set("Content-Type", "application/json")
	q := req.URL.Query() // Add query parameters if needed
	q.Set("mode", mode)
	req.URL.RawQuery = q.Encode()
	return req
}

func makeInvalidDocRequest(method, path string, body io.Reader, mode string, interval string) *http.Request {
	req := httptest.NewRequest(method, path, body)
	// req.SetPathValue("database", "testdb") // Set a test database name
	// req.SetPathValue("path", "doc/coll")   // Invalid path parity for document
	// req.Header.Set("Authorization", "Bearer token123")
	req.Header.Set("Content-Type", "application/json")
	q := req.URL.Query() // Add query parameters if needed
	q.Set("mode", mode)
	req.URL.RawQuery = q.Encode()
	return req
}

// Helper function to create a new HTTP request with path parameters and headers for collections
func makeCollRequest(method, path string, body io.Reader, mode string, interval string, jsonbool bool) *http.Request {
	req := httptest.NewRequest(method, path, body)
	// req.SetPathValue("database", "testdb") // Set a test database name
	// req.SetPathValue("path", "doc/coll/")  // Set a test collection path
	// req.Header.Set("Authorization", "Bearer token123")
	if jsonbool {
		req.Header.Set("Content-Type", "application/json")
	}
	q := req.URL.Query() // Add query parameters if needed
	q.Set("interval", interval)
	req.URL.RawQuery = q.Encode()
	return req
}

func makeInvalidCollRequest(method, path string, body io.Reader, mode string, interval string, jsonbool bool) *http.Request {
	req := httptest.NewRequest(method, path, body)
	// req.SetPathValue("database", "testdb") // Set a test database name
	// req.SetPathValue("path", "doc/")       // Invalid path parity for collection
	// req.Header.Set("Authorization", "Bearer token123")
	if jsonbool {
		req.Header.Set("Content-Type", "application/json")
	}
	q := req.URL.Query() // Add query parameters if needed
	q.Set("interval", interval)
	req.URL.RawQuery = q.Encode()
	return req
}

// Testing GetCollection handler with valid input and unsuccessful authentication
func TestHandleGetCollectionAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing GetCollection handler with Collection that does not exist
func TestHandleGetCollectionNotFound(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return nil, http.StatusNotFound, fmt.Errorf("collection not found") // Simulate collection not found
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 got %d", w.Code)
	}
}

// Testing GetCollection handler with no interval
func TestHandleEmptyGetCollection(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "", false) // Test empty interval

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 got %d", w.Code)
		slog.Error("Response Body:", "body", w.Body.String())
	}
}

// Testing GetCollection handler with default interval
func TestHandleDefaultGetCollection(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "[,]", false) // Test default interval

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 got %d", w.Code)
		slog.Error("Response Body:", "body", w.Body.String())
	}
}

// Testing GetCollection handler with a valid interval
func TestHandleNewGetGoodIntervalCollection(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "[a,z]", false) // Test valid interval

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}
}

// Testing GetCollection handler with no upper bound in interval
func TestHandleNewGetCollectionNoUpperBound(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "[a,]", false) // Test no upper bound

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}
}

// Testing GetCollection handler with no lower bound in interval
func TestHandleNewGetCollectionNoLowerBound(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "[,z]", false) // Test no lower bound

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}
}

// Testing GetCollection handler with a bad right bracket in interval
func TestHandleNewGetCollectionBadRightBracket(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "[a,z", false) // Test missing right bracket

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing GetCollection handler with a bad left bracket in interval
func TestHandleNewGetCollectionBadLeftBracket(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "a,z]", false) // Test missing left bracket

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing GetCollection handler with a bad range in interval
func TestHandleNewGetCollectionBadRange(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path, interval []string) ([]byte, int, error) {
			return []byte(`{"ok":true}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "[a,e,z]", false) // Test multiple commas

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PutCollection handler with Collection that does not yet exist
func TestHandlePutCollection(t *testing.T) {
	mockDS := &mockDatastore{
		PutCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusCreated, nil // Simulate successful creation
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodPut, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 201 got %d", w.Code)
	}
}

// Testing PutCollection handler with Collection that already exists
func TestHandlePutCollectionAlreadyExists(t *testing.T) {
	mockDS := &mockDatastore{
		PutCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusBadRequest, fmt.Errorf("collection already exists") // Simulate already exists error
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodPut, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PutCollection handler with Collection where parent document does not exist
func TestHandlePutCollectionNotFound(t *testing.T) {
	mockDS := &mockDatastore{
		PutCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusNotFound, fmt.Errorf("collection not found") // Simulate parent document not found
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodPut, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 404 got %d", w.Code)
	}
}

// Testing PutCollection handler with valid input but authentication fails
func TestHandlePutCollectionFailAuth(t *testing.T) {
	mockDS := &mockDatastore{
		PutCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodPut, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing PutCollection handler with invalid collection path
func TestHandlePutCollectionInvalidPath(t *testing.T) {
	mockDS := &mockDatastore{
		PutCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeInvalidCollRequest(http.MethodPut, "/v1/testdb/doc/", nil, "", "", false) // Invalid path parity for collection

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing DeleteCollection handler with Collection that exists
func TestHandleDeleteCollection(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusNoContent, nil // Simulate successful deletion
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodDelete, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 204 got %d", w.Code)
	}
}

// Testing DeleteCollection handler with invalid collection path
func TestHandleDeleteCollectionInvalidPath(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusNoContent, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeInvalidCollRequest(http.MethodDelete, "/v1/testdb/doc/", nil, "", "", false) // Invalid path parity for collection

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 404 got %d", w.Code)
	}
}

// Testing DeleteCollection handler with Collection that does not exist
func TestHandleDeleteCollectionNotFound(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusNotFound, fmt.Errorf("collection not found") // Simulate collection not found
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodDelete, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 404 got %d", w.Code)
	}
}

// Testing DeleteCollection handler with valid input but authentication fails
func TestHandleDeleteCollectionFailAuth(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteCollectionFunc: func(db string, path []string) (int, error) {
			return http.StatusNoContent, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodDelete, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing PostCollection handler with valid input that creates a new document in an existing collection
func TestHandlePostCollection(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil // Simulate successful creation
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body, err := json.Marshal(map[string]string{"data": "ok"})
	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}
	req := makeCollRequest(http.MethodPost, "/v1/testdb/doc/coll/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 201 got %d", w.Code)
	}
}

// Testing PostCollection handler with invalid collection path
func TestHandlePostCollectionInvalidPath(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}
	body, err := json.Marshal(map[string]string{"data": "ok"})
	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}

	server := New(rh) // Create a new server instance with the request handler

	req := makeInvalidCollRequest(http.MethodPost, "/v1/testdb/doc/", bytes.NewReader(body), "", "", true) // Invalid path parity for collection
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PostCollection handler with invalid input that fails schema validation
func TestHandlePostCollectionValidationFail(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(true)} // Validator set to fail
	body, err := json.Marshal(map[string]string{"data": "ok"})

	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}

	server := New(rh) // Create a new server instance with the request handler

	req := makeCollRequest(http.MethodPost, "/v1/testdb/doc/coll/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PostCollection handler with valid input but collection does not exist
func TestHandlePostCollectionNotFound(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusNotFound, fmt.Errorf("collection not found") // Simulate collection not found
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}
	body, err := json.Marshal(map[string]string{"data": "ok"})
	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}

	server := New(rh) // Create a new server instance with the request handler

	req := makeCollRequest(http.MethodPost, "/v1/testdb/doc/coll/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 404 got %d", w.Code)
	}
}

// Testing PostCollection handler with non-JSON content type
func TestHandlePostCollectionNoJSONHeader(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	req := makeCollRequest(http.MethodPost, "/v1/testdb/doc/coll/", bytes.NewReader([]byte("not json")), "", "", false) // Post with non-JSON body
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PostCollection handler with valid input but authentication fails
func TestHandlePostCollectionAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail
	body, err := json.Marshal(map[string]string{"data": "ok"})

	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}

	server := New(rh) // Create a new server instance with the request handler

	req := makeCollRequest(http.MethodPost, "/v1/testdb/doc/coll/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing GetDatabase handler with no interval
func TestHandleNewEmptyGetDatabase(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "", false) // Test empty interval

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}
}

// Testing GetDatabase handler with default interval
func TestHandleNewDefaultGetDatabase(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "[,]", false) // Test default interval

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}
}

// Testing GetDatabase handler with no upper bound in interval
func TestHandleNewGetDatabaseNoUpperBound(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "[a,]", false) // Test no upper bound

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}

}

// Testing GetDatabase handler with no lower bound in interval
func TestHandleNewGetDatabaseNoLowerBound(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "[,z]", false) // Test no lower bound

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}
}

// Testing GetDatabase handler with a valid interval
func TestHandleNewGetGoodIntervalDatabase(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "[a,z]", false) // Test valid interval

	server.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 200 got %d", w.Code)
	}
}

// Testing GetDatabase handler with valid input and unsuccessful authentication
func TestHandleGetDatabaseAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing GetDatabase handler with a bad right bracket in interval
func TestHandleNewGetDatabaseBadRightBracket(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "[a,z", false) // Test missing right bracket

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing GetDatabase handler with a bad left bracket in interval
func TestHandleNewGetDatabaseBadLeftBracket(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "a,z]", false) // Test missing left bracket

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing GetDatabase handler with a bad range in interval
func TestHandleNewGetDatabaseBadRange(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return []byte(`{"db":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "[a,e,z]", false) // Test multiple commas

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PostDatabase handler with valid input that creates a new document in an existing database
func TestHandlePostDatabase(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil // Simulate successful creation
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body, err := json.Marshal(map[string]string{"data": "ok"})
	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}

	req := makeDBRequest(http.MethodPost, "/v1/testdb/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 201 got %d", w.Code)
	}
}

// Testing PostDatabase handler with valid input but authentication fails
func TestHandlePostDatabaseAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail
	server := New(rh)                                                                                             // Create a new server instance with the request handler

	body, err := json.Marshal(map[string]string{"data": "ok"})
	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}

	req := makeDBRequest(http.MethodPost, "/v1/testdb/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing PostDatabase handler with invalid input that fails schema validation
func TestHandlePostDatabaseValidationFail(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(true)} // Validator set to fail
	server := New(rh)                                                                                             // Create a new server instance with the request handler

	body, err := json.Marshal(map[string]string{"data": "ok"})
	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}
	req := makeDBRequest(http.MethodPost, "/v1/testdb/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PostDatabase handler with valid input but database does not exist
func TestHandlePostDatabaseNotFound(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusNotFound, fmt.Errorf("database not found") // Simulate database not found
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}
	server := New(rh) // Create a new server instance with the request handler

	body, err := json.Marshal(map[string]string{"data": "ok"})
	if err != nil {
		slog.Error("Response Body:", "body", string(body))
		t.Fatalf("failed to marshal request body: %v", err)
	}
	req := makeDBRequest(http.MethodPost, "/v1/testdb/", bytes.NewReader(body), "", "", true)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 404 got %d", w.Code)
	}
}

// Testing PostDatabase handler with no JSON content type
func TestHandlePostDatabaseNoJSONHeader(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`not json`)
	req := makeDBRequest(http.MethodPost, "/v1/testdb/", body, "", "", false) // Post with non-JSON body
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing PutDatabase handler with that fails authentication
func TestHandlePutDatabaseFailAuth(t *testing.T) {
	mockDS := &mockDatastore{
		PutDatabaseFunc: func(db string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	req := makeDBRequest(http.MethodPut, "/v1/testdb", nil, "", "", false)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing DeleteDatabase handler with that fails authentication
func TestHandleDeleteDatabaseFailAuth(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteDatabaseFunc: func(db string) (int, error) {
			return http.StatusNoContent, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	req := makeDBRequest(http.MethodDelete, "/v1/testdb", nil, "", "", false)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing PutDocument handler with valid input that creates or overwrites a document in an existing database
func TestHandleNewPutDocumentOverwrite(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`{"doc":"ok"}`)
	req := makeDocRequest(http.MethodPut, "/v1/testdb/doc", body, "overwrite", "") // Test overwrite mode param
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 201 got %d", w.Code)
	}
}

// Testing PutDocument handler with valid input that creates a document in an existing database without overwriting (should still work just testing mode param)
func TestHandleNewPutDocumentNoOverwrite(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`{"doc":"ok"}`)
	req := makeDocRequest(http.MethodPut, "/v1/testdb/doc", body, "nooverwrite", "") // Test nooverwrite mode param
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 201 got %d", w.Code)
	}
}

// Testing PutDocument handler with valid input that creates a document in an existing database without specifying mode (should still work just testing default behavior)
func TestHandleNewPutDocumentEmpty(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`{"doc":"ok"}`)
	req := makeDocRequest(http.MethodPut, "/v1/testdb/doc", body, "", "") // Test default mode param
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 201 got %d", w.Code)
	}
}

// Testing PutDocument handler with invalid input that fails authentication
func TestHandlePutDocumentAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`{"doc":"ok"}`)
	req := makeDocRequest(http.MethodPut, "/v1/testdb/doc", body, "overwrite", "")
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing PutDocument handler with a document that already exists and mode set to nooverwrite
func TestHandlePutDocumentAlreadyExists(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusPreconditionFailed, fmt.Errorf("document already exists") // Simulate already exists error
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`{"doc":"ok"}`)
	req := makeDocRequest(http.MethodPut, "/v1/testdb/doc", body, "nooverwrite", "") // Test nooverwrite mode param (but doesn't matter here since datastore simulates already exists)
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusPreconditionFailed {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 412 got %d", w.Code)
	}
}

// Testing PutDocument handler with invalid mode parameter
func TestHandlePutDocumentWithWrongMode(t *testing.T) {
	mockDS := &mockDatastore{
		PutDocumentFunc: func(db string, path []string, body []byte, username, mode string) (int, error) {
			return http.StatusCreated, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`{"doc":"ok"}`)
	req := makeDocRequest(http.MethodPut, "/v1/testdb/doc", body, "wrongmode", "") // Test invalid mode param
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 400 got %d", w.Code)
	}
}

// Testing DeleteDocument handler with Document that exists
func TestHandleDeleteDocument(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteDocumentFunc: func(db string, path []string) (int, error) {
			return http.StatusNoContent, nil // Simulate successful deletion
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDocRequest(http.MethodDelete, "/v1/testdb/doc", nil, "", "")

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 204 got %d", w.Code)
	}
}

// Testing DeleteDocument handler with Authentication failure
func TestHandleDeleteDocumentAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteDocumentFunc: func(db string, path []string) (int, error) {
			return http.StatusNoContent, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDocRequest(http.MethodDelete, "/v1/testdb/doc", nil, "", "")

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing GetDocument handler with authentication failure
func TestHandleGetDocumentAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		GetDocumentFunc: func(db string, path []string) ([]byte, int, error) {
			return []byte(`{"doc":"ok"}`), http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDocRequest(http.MethodGet, "/v1/testdb/doc", nil, "", "")

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 got %d", w.Code)
	}
}

// Testing DeleteDocument handler with invalid path that does not point to a document (i.e. odd number of segments)
func TestHandleDeleteDocumentInvalidPath(t *testing.T) {
	mockDS := &mockDatastore{
		DeleteDocumentFunc: func(db string, path []string) (int, error) {
			return http.StatusNoContent, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeInvalidDocRequest(http.MethodDelete, "/v1/testdb/doc/collec", nil, "", "") // Invalid path parity to be a document

	server.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 404 got %d", w.Code)
	}
}

// Testing GetCollection handler with a server error
func TestHandleGetCollectionServerError(t *testing.T) {
	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path []string, interval []string) ([]byte, int, error) {
			return nil, http.StatusInternalServerError, fmt.Errorf("internal server error") // Simulate server error
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeCollRequest(http.MethodGet, "/v1/testdb/doc/coll/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 500 got %d", w.Code)
	}
}

// Testing GetDatabase handler with a server error
func TestHandleGetDatabaseServerError(t *testing.T) {
	mockDS := &mockDatastore{
		GetDatabaseFunc: func(db string, params []string) ([]byte, int, error) {
			return nil, http.StatusInternalServerError, fmt.Errorf("internal server error") // Simulate server error
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDBRequest(http.MethodGet, "/v1/testdb/", nil, "", "", false)

	server.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 500 got %d", w.Code)
	}
}

// Testing GetDocument handler with a server error
func TestHandleGetDocumentServerError(t *testing.T) {
	mockDS := &mockDatastore{
		GetDocumentFunc: func(db string, path []string) ([]byte, int, error) {
			return nil, http.StatusInternalServerError, fmt.Errorf("internal server error") // Simulate server error
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false)}

	server := New(rh) // Create a new server instance with the request handler

	w := httptest.NewRecorder()
	req := makeDocRequest(http.MethodGet, "/v1/testdb/doc", nil, "", "")

	server.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 500 got %d", w.Code)
	}
}

// Testing PatchDocument handler where that fails authentication
func TestHandlePatchDocumentAuthFail(t *testing.T) {
	mockDS := &mockDatastore{
		PatchDocumentFunc: func(db string, path []string, body []byte, username string) (bool, string, int, error) {
			return false, "", http.StatusOK, nil
		},
	}
	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(true), validator: newMockValidator(false)} // Authenticator set to fail

	server := New(rh) // Create a new server instance with the request handler

	body := bytes.NewBufferString(`[{"Op": "ObjectRemove", "path": "/name", "value": "Bob"}]`)
	req := makeDocRequest(http.MethodPatch, "/v1/testdb/doc", body, "", "")
	w := httptest.NewRecorder()

	server.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		slog.Error("Response Body:", "body", w.Body.String())
		t.Errorf("expected 401 got %d", w.Code)
	}
}

func TestCatchAllHandlers(t *testing.T) {
	// --- Test case 1: Catch-all for unknown paths ---
	t.Run("NotFoundHandler for unknown paths", func(t *testing.T) {
		rh := &RequestHandler{}
		server := New(*rh)
		methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

		for _, method := range methods {
			t.Run(method, func(t *testing.T) {
				req := httptest.NewRequest(method, "/some/unknown/path", nil)
				w := httptest.NewRecorder()
				server.ServeHTTP(w, req)

				resp := w.Result()
				body, _ := io.ReadAll(resp.Body)
				defer resp.Body.Close()

				if resp.StatusCode != http.StatusNotFound {
					t.Errorf("expected status %d Not Found, got %d", http.StatusNotFound, resp.StatusCode)
				}
				if !strings.Contains(string(body), "Not Found") {
					t.Errorf("expected body to contain 'Not Found', got '%s'", string(body))
				}
			})
		}
	})

	// --- Test case 2: Catch-all for /v1/ with FAILED auth ---
	t.Run("badGatewayHandler for /v1/ with failed auth", func(t *testing.T) {
		// Configure mock auth to FAIL
		rh := &RequestHandler{auth: newMockAuthenticator(true)}
		server := New(*rh)
		methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

		for _, method := range methods {
			t.Run(method, func(t *testing.T) {
				req := httptest.NewRequest(method, "/v1/", nil)
				req.Header.Set("Authorization", "Bearer badtoken") // Send a token that will fail validation
				w := httptest.NewRecorder()
				server.ServeHTTP(w, req)

				resp := w.Result()
				defer resp.Body.Close()

				// Expect a 401 Unauthorized because the auth check fails.
				if resp.StatusCode != http.StatusUnauthorized {
					t.Errorf("expected status %d Unauthorized, got %d", http.StatusUnauthorized, resp.StatusCode)
				}
			})
		}
	})

	// --- NEW Test case 3: Catch-all for /v1/ with SUCCEEDED auth ---
	t.Run("badGatewayHandler for /v1/ with successful auth", func(t *testing.T) {
		// Configure mock auth to SUCCEED
		rh := &RequestHandler{auth: newMockAuthenticator(false)}
		server := New(*rh)
		methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

		for _, method := range methods {
			t.Run(method, func(t *testing.T) {
				req := httptest.NewRequest(method, "/v1/", nil)
				// An Authorization header is required to pass the initial check in the handler
				req.Header.Set("Authorization", "Bearer goodtoken")
				w := httptest.NewRecorder()
				server.ServeHTTP(w, req)

				resp := w.Result()
				body, _ := io.ReadAll(resp.Body)
				defer resp.Body.Close()

				// After successful auth, the handler should proceed and return 502 Bad Gateway.
				if resp.StatusCode != http.StatusBadGateway {
					t.Errorf("expected status %d Bad Gateway, got %d", http.StatusBadGateway, resp.StatusCode)
				}
				if !strings.Contains(string(body), "Bad Gateway") {
					t.Errorf("expected body to contain 'Bad Gateway', got '%s'", string(body))
				}
			})
		}
	})
}
