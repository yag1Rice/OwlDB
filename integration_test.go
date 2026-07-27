package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/auth"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/cli_reader"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/patcher"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/requests"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/skiplist"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/sse"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/storage"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/validator"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Define a struct that matches the expected document structure
type testDocument struct {
	Name   string `json:"name"`            // Required field
	Age    int    `json:"age"`             // Optional field
	Active bool   `json:"active"`          // Optional field
	Email  string `json:"email,omitempty"` // Optional field added via patch
}

// Wrapper struct to match the API response format
type testDocumentResponse struct {
	Doc testDocument `json:"doc"` // Wrap the document in a "doc" field
}

type testTokenResponse struct {
	Token string `json:"token"` // Token is the authentication token
}

type testPatchResponse struct {
	Uri         string `json:"uri"`
	PatchFailed bool   `json:"patchFailed"`
	Message     string `json:"message"`
}

// setupTestFiles creates temporary test files and returns their paths and cleanup function
func setupTestFiles(t *testing.T) (schemaFile, tokenFile string, cleanup func()) {
	t.Helper()

	// Create temporary directory
	tempDir, err := os.MkdirTemp("", "owldb_test")
	if err != nil {
		t.Fatal(err)
	}

	// Create test schema file that allows additional properties
	schemaContent := `{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"title": "Test Document Schema",
		"type": "object",
		"properties": {
			"name": {"type": "string"},
			"age": {"type": "number"},
			"active": {"type": "boolean"},
			"email": {"type": "string"}
		},
		"required": ["name"],
		"additionalProperties": true
	}`

	schemaFile = filepath.Join(tempDir, "test_schema.json")
	err = os.WriteFile(schemaFile, []byte(schemaContent), 0644)
	if err != nil {
		t.Fatal(err)
	}

	// Create test token file
	tokenContent := `{
		"user1": "token123",
		"admin": "admintoken456",
		"logout": "logouttoken789"
	}`

	tokenFile = filepath.Join(tempDir, "tokens.json")
	err = os.WriteFile(tokenFile, []byte(tokenContent), 0644)
	if err != nil {
		t.Fatal(err)
	}

	cleanup = func() {
		err := os.RemoveAll(tempDir)
		if err != nil {
			t.Fatal(err)
		}
	}

	return schemaFile, tokenFile, cleanup
}

// setupTestServer creates a complete test server with all components
func setupTestServer(t *testing.T, schemaFile, tokenFile string) *httptest.Server {
	t.Helper()

	// Initialize validator
	schemaValidator, err := validator.NewValidator(schemaFile)
	if err != nil {
		t.Fatal(err)
	}

	// Initialize storage components
	const skipListLevels = 16
	collectionFactory := func() storage.DBIndex[string, storage.Collection] {
		return skiplist.NewStringSkipList[storage.Collection](skipListLevels)
	}
	documentFactory := func() storage.DBIndex[string, storage.Document] {
		return skiplist.NewStringSkipList[storage.Document](skipListLevels)
	}

	docPatcher := patcher.NewPatcher()
	pubSub := sse.NewPubSubManager()
	registry := storage.NewRegistry(collectionFactory, documentFactory, schemaValidator, docPatcher, pubSub)

	// Initialize auth manager
	authMgr := auth.NewDefaultManager()

	// Load tokens if token file exists
	tokenMap := cli_reader.ParseTokenFile(tokenFile)
	if len(tokenMap) > 0 {
		authMgr.InstallStaticTokens(tokenMap)
	}

	// Initialize request handler
	requestHandler := requests.NewRequestHandler(registry, authMgr, schemaValidator, pubSub)
	handler := requests.New(requestHandler)

	// Create test server
	server := httptest.NewServer(handler)

	return server
}

// TestSimpleSystemIntegration tests the entire system working together in a simple scenario
func TestSimpleSystemIntegration(t *testing.T) {
	schemaFile, tokenFile, cleanup := setupTestFiles(t)
	defer cleanup()

	server := setupTestServer(t, schemaFile, tokenFile)
	defer server.Close()

	// Login to get a token for testing
	loginBody := `{"username": "testuser"}`
	req, err := http.NewRequest("POST", server.URL+"/auth", strings.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Error("Error closing response body", "Error", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Login failed with status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	var tokenResponse testTokenResponse
	err = json.Unmarshal(body, &tokenResponse)
	if err != nil {
		t.Fatal(err)
	}

	token := tokenResponse.Token
	if token == "" {
		t.Fatal("Failed to get token from login response")
	}

	t.Run("DatabaseLifecycle", func(t *testing.T) {
		// Create database
		req, err := http.NewRequest("PUT", server.URL+"/v1/testdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d, got %d", http.StatusCreated, resp.StatusCode)
		}

		// Get database
		req, err = http.NewRequest("GET", server.URL+"/v1/testdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		var testDocResponses []testDocumentResponse
		err = json.Unmarshal(body, &testDocResponses)
		if err != nil {
			t.Fatal(err)
		}
		if len(testDocResponses) != 0 {
			t.Errorf("Expected empty database, got %d documents", len(testDocResponses))
		}
	})

	t.Run("DocumentLifecycle", func(t *testing.T) {
		// Create database first (use unique name)
		req, err := http.NewRequest("PUT", server.URL+"/v1/docdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		_, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		// Create document
		validDoc := `{"name": "Alice", "age": 25, "active": true}`
		req, err = http.NewRequest("PUT", server.URL+"/v1/docdb/alice", strings.NewReader(validDoc))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d, got %d", http.StatusCreated, resp.StatusCode)
		}

		// Get document
		req, err = http.NewRequest("GET", server.URL+"/v1/docdb/alice", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}

		var docResp testDocumentResponse
		err = json.Unmarshal(body, &docResp)
		if err != nil {
			t.Fatal(err)
		}

		expectedDoc := testDocument{
			Name:   "Alice",
			Age:    25,
			Active: true,
		}

		if docResp.Doc != expectedDoc {
			t.Errorf("Document content mismatch. Got: %+v, Expected: %+v", docResp.Doc, expectedDoc)
		}

		// Patch document - add email field
		patches := `[{"Op": "ObjectAdd", "path": "/email", "value": "alice@example.com"}]`
		req, err = http.NewRequest("PATCH", server.URL+"/v1/docdb/alice", strings.NewReader(patches))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
		}

		// Verify patch
		req, err = http.NewRequest("GET", server.URL+"/v1/docdb/alice", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}

		err = json.Unmarshal(body, &docResp)
		if err != nil {
			t.Fatal(err)
		}

		expectedDoc.Email = "alice@example.com"
		if docResp.Doc != expectedDoc {
			t.Errorf("After patch, document content mismatch. Got: %+v, Expected: %+v", docResp.Doc, expectedDoc)
		}

		// Delete document
		req, err = http.NewRequest("DELETE", server.URL+"/v1/docdb/alice", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		// Accept both 200 and 204 for delete operations
		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("Expected status %d, got %d", http.StatusNoContent, resp.StatusCode)
		}

		// Verify deletion
		req, err = http.NewRequest("GET", server.URL+"/v1/docdb/alice", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
		}
	})

	// Test authentication possibilities
	t.Run("AuthenticationFlow", func(t *testing.T) {
		// Create the database first
		req, err := http.NewRequest("PUT", server.URL+"/v1/authdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer token123")
		_, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		// Test with static token from file
		req, err = http.NewRequest("GET", server.URL+"/v1/authdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer token123")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for valid static token, got %d", http.StatusOK, resp.StatusCode)
		}

		// Test with valid token from login
		req, err = http.NewRequest("GET", server.URL+"/v1/authdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for valid login token, got %d", http.StatusOK, resp.StatusCode)
		}

		// Test with invalid token
		req, err = http.NewRequest("GET", server.URL+"/v1/authdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer invalidtoken")

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Expected status %d for invalid token, got %d", http.StatusUnauthorized, resp.StatusCode)
		}

		// Test without token
		req, err = http.NewRequest("GET", server.URL+"/v1/authdb", nil)
		if err != nil {
			t.Fatal(err)
		}

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Expected status %d for missing token, got %d", http.StatusUnauthorized, resp.StatusCode)
		}

		// Test logout
		req, err = http.NewRequest("DELETE", server.URL+"/auth", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer logouttoken789")

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("Expected status %d for successful logout, got %d", http.StatusOK, resp.StatusCode)
		}

		// Verify token is invalidated
		req, err = http.NewRequest("GET", server.URL+"/v1/authdb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer logouttoken789")

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Expected status %d for using logged out token, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	// Test schema validation possibilities
	t.Run("SchemaValidation", func(t *testing.T) {
		// Create database first
		req, err := http.NewRequest("PUT", server.URL+"/v1/schemadb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		_, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		// Try to create invalid document
		invalidDoc := `{"age": 25, "active": true}` // missing required "name" field
		req, err = http.NewRequest("PUT", server.URL+"/v1/schemadb/invalid", strings.NewReader(invalidDoc))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("Expected status %d for invalid document, got %d", http.StatusBadRequest, resp.StatusCode)
		}

		// Create valid document
		validDoc := `{"name": "Bob", "age": 30, "active": false}`
		req, err = http.NewRequest("PUT", server.URL+"/v1/schemadb/bob", strings.NewReader(validDoc))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")

		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d for valid document, got %d", http.StatusCreated, resp.StatusCode)
		}
	})

	t.Run("ConcurrentOperations", func(t *testing.T) {
		// Create database
		req, _ := http.NewRequest("PUT", server.URL+"/v1/concurrentdb", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		http.DefaultClient.Do(req)

		// Perform concurrent document operations
		const numGoroutines = 10
		done := make(chan bool, numGoroutines)

		for i := 0; i < numGoroutines; i++ {
			go func(id int) {
				defer func() { done <- true }()

				// Create document
				doc := fmt.Sprintf(`{"name": "User%d", "age": %d, "active": true}`, id, 20+id)
				req, _ := http.NewRequest("PUT", server.URL+fmt.Sprintf("/v1/concurrentdb/user%d", id), strings.NewReader(doc))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")

				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("Error creating document %d: %v", id, err)
					return
				}
				resp.Body.Close()

				if resp.StatusCode != http.StatusCreated {
					t.Errorf("Expected status %d for document %d, got %d", http.StatusCreated, id, resp.StatusCode)
					return
				}

				// Read document back
				req, _ = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/concurrentdb/user%d", id), nil)
				req.Header.Set("Authorization", "Bearer "+token)

				resp, err = http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("Error reading document %d: %v", id, err)
					return
				}
				defer resp.Body.Close()

				if resp.StatusCode != http.StatusOK {
					t.Errorf("Expected status %d for reading document %d, got %d", http.StatusOK, id, resp.StatusCode)
					return
				}

				body, _ := io.ReadAll(resp.Body)
				var docResp testDocumentResponse
				json.Unmarshal(body, &docResp)
				docData := docResp.Doc

				expectedName := fmt.Sprintf("User%d", id)
				if docData.Name != expectedName {
					t.Errorf("Expected name %s for document %d, got %v", expectedName, id, docData.Name)
				}
			}(i)
		}

		// Wait for all goroutines to complete
		for i := 0; i < numGoroutines; i++ {
			select {
			case <-done:
				// Goroutine completed
			case <-time.After(30 * time.Second):
				t.Fatal("Timeout waiting for concurrent operations to complete")
			}
		}
	})
}

// Helper function to create a database for tests
func createTestDB(t *testing.T, serverURL, dbName, token string) {
	t.Helper()
	req, err := http.NewRequest("PUT", serverURL+"/v1/"+dbName, nil)
	if err != nil {
		t.Fatalf("Failed to create request for database %s: %v", dbName, err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Failed to create database %s: %v", dbName, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Error("Error closing response body", "Error", err)
		}
	}()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Failed to create database %s, status code: %d", dbName, resp.StatusCode)
	}
}

// TestAdvancedSystemIntegration contains the advanced test cases that go beyond simple CRUD operations
func TestAdvancedSystemIntegration(t *testing.T) {
	schemaFile, tokenFile, cleanup := setupTestFiles(t)
	defer cleanup()

	server := setupTestServer(t, schemaFile, tokenFile)
	defer server.Close()

	// Login to get a dynamic token for testing
	loginBody := `{"username": "testuser"}`
	req, err := http.NewRequest("POST", server.URL+"/auth", strings.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Error("Error closing response body", "Error", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Login failed with status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var tokenResponse testTokenResponse
	if err := json.Unmarshal(body, &tokenResponse); err != nil {
		t.Fatal(err)
	}
	token := tokenResponse.Token
	if token == "" {
		t.Fatal("Failed to get token from login response")
	}

	// --- Document Creation and Deletion ---
	t.Run("Create one document", func(t *testing.T) {
		dbName := "create_one_db"
		createTestDB(t, server.URL, dbName, token)
		docBody := `{"name": "single_doc"}`
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/doc1", strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d, got %d", http.StatusCreated, resp.StatusCode)
		}
	})

	t.Run("Create many documents", func(t *testing.T) {
		dbName := "create_many_db"
		createTestDB(t, server.URL, dbName, token)
		for i := 0; i < 10; i++ {
			docID := fmt.Sprintf("doc%d", i)
			docBody := fmt.Sprintf(`{"name": "%s"}`, docID)
			req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			if resp.StatusCode != http.StatusCreated {
				t.Errorf("Expected status %d for doc %d, got %d", http.StatusCreated, i, resp.StatusCode)
			}
		}

		// Verify by listing the database
		req, err := http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var manyDbResponse []testDocumentResponse
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &manyDbResponse)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if len(manyDbResponse) != 10 {
			t.Errorf("Expected 10 documents, found %d", len(manyDbResponse))
		}
	})

	t.Run("Create duplicate documents", func(t *testing.T) {
		dbName := "duplicate_db"
		docID := "dup_doc"
		createTestDB(t, server.URL, dbName, token)
		docBody := `{"name": "duplicate"}`
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d on first create, got %d", http.StatusCreated, resp.StatusCode)
		}

		// Send the exact same request again
		req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d on duplicate create (overwrite), got %d", http.StatusOK, resp.StatusCode)
		}
	})

	t.Run("Create, delete, recreate document", func(t *testing.T) {
		dbName := "recreate_db"
		docID := "recreate_doc"
		createTestDB(t, server.URL, dbName, token)
		docBody := `{"name": "recreate"}`

		// Create
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Expected status %d on create, got %d", http.StatusCreated, resp.StatusCode)
		}

		// Delete
		req, err = http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/"+docID, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("Expected status %d on delete, got %d", http.StatusNoContent, resp.StatusCode)
		}

		// Recreate
		req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d on recreate, got %d", http.StatusCreated, resp.StatusCode)
		}
	})

	t.Run("Delete non-existent document", func(t *testing.T) {
		dbName := "delete_nonexistent_db"
		createTestDB(t, server.URL, dbName, token)
		req, err := http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/nonexistent", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
		}
	})

	// --- PUT with mode=overwrite ---
	t.Run("Put a new document with mode=overwrite", func(t *testing.T) {
		dbName := "put_new_overwrite"
		docID := "newdoc"
		createTestDB(t, server.URL, dbName, token)

		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"new"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		q := req.URL.Query()
		q.Set("mode", "overwrite")
		req.URL.RawQuery = q.Encode()

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d for new doc with overwrite, got %d", http.StatusCreated, resp.StatusCode)
		}
	})

	t.Run("Put an existing document with mode=overwrite", func(t *testing.T) {
		dbName := "put_existing_overwrite"
		docID := "existingdoc"
		createTestDB(t, server.URL, dbName, token)

		// Create the document first
		req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"original"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		http.DefaultClient.Do(req)

		// Send PUT request again with overwrite mode
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"updated"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		q := req.URL.Query()
		q.Set("mode", "overwrite")
		req.URL.RawQuery = q.Encode()

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for existing doc with overwrite, got %d", http.StatusOK, resp.StatusCode)
		}
	})

	// --- Authorization ---
	t.Run("Create document without authorization", func(t *testing.T) {
		dbName := "auth_create_db"
		createTestDB(t, server.URL, dbName, token) // DB creation needs auth
		docBody := `{"name": "unauthorized_doc"}`
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/doc1", strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		// No Authorization header
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	t.Run("Delete document without authorization", func(t *testing.T) {
		dbName := "auth_delete_db"
		docID := "doc1"
		createTestDB(t, server.URL, dbName, token)
		// Create doc with auth first
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"deleteme"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		_, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		// Attempt delete without auth
		req, err = http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/"+docID, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	// --- Database Queries ---
	t.Run("Database interval queries", func(t *testing.T) {
		dbName := "interval_query_db"
		createTestDB(t, server.URL, dbName, token)
		docs := []string{"doc-a", "doc-b", "doc-c", "doc-d", "doc-e"}
		for _, docID := range docs {
			docBody := fmt.Sprintf(`{"name": "%s"}`, docID)
			req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			_, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
		}

		// Query interval [doc-b, doc-d]
		req, err := http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q := req.URL.Query() // Add query parameters if needed
		q.Set("interval", "[doc-b,doc-d]")
		req.URL.RawQuery = q.Encode()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var databaseResp []testDocumentResponse
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &databaseResp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCount := 3 // doc-b, doc-c, doc-d
		if len(databaseResp) != expectedCount {
			t.Errorf("Expected %d documents in interval query, got %d", expectedCount, len(databaseResp))
		}

		// Query interval (all docs)
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query() // Add query parameters if needed
		q.Set("interval", "[,]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &databaseResp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCount = 5 // doc-b, doc-c, doc-d, doc-e, doc-a
		if len(databaseResp) != expectedCount {
			t.Errorf("Expected %d documents in interval query, got %d", expectedCount, len(databaseResp))
		}

		// Query interval with no matches
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query() // Add query parameters if needed
		q.Set("interval", "[doc-q,doc-z]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &databaseResp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCount = 0 // No matches
		if len(databaseResp) != expectedCount {
			t.Errorf("Expected %d documents in interval query, got %d", expectedCount, len(databaseResp))
		}

		// Inverted interval (should return no docs) FIXME
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query() // Add query parameters if needed
		q.Set("interval", "[doc-d,doc-b]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}

		err = json.Unmarshal(body, &databaseResp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCount = 0 // Inverted interval
		if len(databaseResp) != expectedCount {
			t.Errorf("Expected %d documents in inverted interval query, got %d", expectedCount, len(databaseResp))
		}

		// Query interval with no upper bound
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query() // Add query parameters if needed
		q.Set("interval", "[doc-c,]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &databaseResp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCount = 3 // doc-c, doc-d, doc-e
		if len(databaseResp) != expectedCount {
			t.Errorf("Expected %d documents in interval query with no upper bound, got %d", expectedCount, len(databaseResp))
		}

		// Query interval with no lower bound
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query() // Add query parameters if needed
		q.Set("interval", "[,doc-b]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &databaseResp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCount = 2 // doc-a, doc-b
		if len(databaseResp) != expectedCount {
			t.Errorf("Expected %d documents in interval query with no lower bound, got %d", expectedCount, len(databaseResp))
		}

	})

	// --- Advanced Operations ---
	t.Run("Sequence of Operations", func(t *testing.T) {
		dbName := "sequence_db"
		createTestDB(t, server.URL, dbName, token)

		// 1. Create doc1
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/doc1", strings.NewReader(`{"name": "doc1"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Expected status %d for doc1 creation, got %d", http.StatusCreated, resp.StatusCode)
		}

		// 2. Create doc2
		req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/doc2", strings.NewReader(`{"name": "doc2"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Expected status %d for doc2 creation, got %d", http.StatusCreated, resp.StatusCode)
		}

		// 3. Patch doc1
		patches := `[{"Op": "ObjectAdd", "path": "/age", "value": 30}]`
		req, err = http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/doc1", strings.NewReader(patches))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected status %d for doc1 patch, got %d", http.StatusOK, resp.StatusCode)
		}

		// 4. Get doc1 and verify patch
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName+"/doc1", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var docResp testDocumentResponse
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &docResp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if docResp.Doc.Age != 30 {
			t.Errorf("Expected age to be 30 after patch, got %d", docResp.Doc.Age)
		}

		// 5. Delete doc2
		req, err = http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/doc2", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		_, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		// 6. Verify doc2 is deleted
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName+"/doc2", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status %d for deleted doc, got %d", http.StatusNotFound, resp.StatusCode)
		}

		// 7. Verify only doc1 remains in database
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var databaseResp []testDocumentResponse
		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &databaseResp)
		if err != nil {
			t.Fatal(err)
		}
		if len(databaseResp) != 1 {
			t.Errorf("Expected 1 document in database, found %d", len(databaseResp))
		}
	})

	t.Run("Successful no-overwrite PUT", func(t *testing.T) {
		dbName := "nooverwrite_db"
		createTestDB(t, server.URL, dbName, token)
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/newdoc", strings.NewReader(`{"name":"new"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		q := req.URL.Query()
		q.Set("mode", "nooverwrite")
		req.URL.RawQuery = q.Encode()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d for successful no-overwrite PUT, got %d", http.StatusCreated, resp.StatusCode)
		}
	})

	t.Run("Unsuccessful no-overwrite PUT", func(t *testing.T) {
		dbName := "nooverwrite_fail_db"
		docID := "existingdoc"
		createTestDB(t, server.URL, dbName, token)
		// Create the document first
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"existing"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		// Attempt to create it again with the no-overwrite header
		req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"new"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		q := req.URL.Query()
		q.Set("mode", "nooverwrite")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusPreconditionFailed {
			t.Errorf("Expected status %d for unsuccessful no-overwrite PUT, got %d", http.StatusPreconditionFailed, resp.StatusCode)
		}
	})

	// --- Patching ---
	t.Run("Patch operations", func(t *testing.T) {
		dbName := "patch_db"
		docID := "patch_doc"
		createTestDB(t, server.URL, dbName, token)
		// Initial document
		docBody := `{"name": "patch_me", "tags": ["initial"], "details": {"city": "Houston"}, "mixedArray": [1, "two"]}`
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		_, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		// Sub-tests for different patch scenarios
		t.Run("Patch ObjectAdd to document", func(t *testing.T) {
			patches := `[{"Op": "ObjectAdd", "path": "/email", "value": "test@example.com"}]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
		})

		t.Run("Patch ArrayAdd to document", func(t *testing.T) {
			patches := `[{"Op": "ArrayAdd", "path": "/tags/-", "value": "new_tag"}]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
		})

		t.Run("Patch ArrayRemove from document", func(t *testing.T) {
			patches := `[{"Op": "ArrayRemove", "path": "/tags", "value": "initial"}]` // remove "initial"
			req, err := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
		})

		t.Run("Patch nested paths", func(t *testing.T) {
			patches := `[{"Op": "ArrayAdd", "path": "/details/rating", "value": 0}]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
		})

		t.Run("Patch with various JSON types", func(t *testing.T) {
			// Add various types to an object and an array
			patches := `[
				{"Op": "ObjectAdd", "path": "/obj_num", "value": 123.45},
				{"Op": "ObjectAdd", "path": "/obj_bool", "value": false},
				{"Op": "ObjectAdd", "path": "/obj_null", "value": null},
				{"Op": "ObjectAdd", "path": "/obj_nested_obj", "value": {"a":1}},
				{"Op": "ObjectAdd", "path": "/obj_nested_arr", "value": [1,2]},
				{"Op": "ArrayAdd", "path": "/mixedArray/-", "value": true},
				{"Op": "ArrayAdd", "path": "/mixedArray/-", "value": null},
				{"Op": "ArrayAdd", "path": "/mixedArray/-", "value": {"b":2}},
				{"Op": "ArrayAdd", "path": "/mixedArray/-", "value": [3,4]}
			]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
		})

		t.Run("Patch fails on missing required field", func(t *testing.T) {
			// Removing the required "name" field should fail
			patches := `[{"Op": "ObjectAdd", "path": "/name"}]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
			}
		})

		t.Run("Patch to missing document", func(t *testing.T) {
			patches := `[{"Op": "ObjectAdd", "path": "/any", "value": 1}]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/nonexistent", strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("Expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
			}
		})

		t.Run("Patch to missing database", func(t *testing.T) {
			patches := `[{"Op": "ObjectAdd", "path": "/any", "value": 1}]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/missingdb/doc1", strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("Expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
			}
		})

		t.Run("Patch to missing database in a long path", func(t *testing.T) {
			patches := `[{"Op": "ObjectAdd", "path": "/any", "value": 1}]`
			req, err := http.NewRequest("PATCH", server.URL+"/v1/missingdb/doc1/coll1/doc2", strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("Expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
			}
		})

		t.Run("Patch a document in a long path", func(t *testing.T) {
			// Create a document at /v1/db/parent/child/doc
			parentDocID := "parent"
			childCollID := "child"
			longDocID := parentDocID + "/" + childCollID + "/" + docID
			parentBody := `{"name": "parent_doc"}`
			childBody := `{"name": "child_doc"}`
			req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+parentDocID, strings.NewReader(parentBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			_, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+parentDocID+"/"+childCollID+"/", strings.NewReader(childBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			_, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}

			req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+longDocID, strings.NewReader(docBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			_, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}

			// Now patch the long path document
			patches := `[{"Op": "ObjectAdd", "path": "/patched", "value": true}]`
			req, err = http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+longDocID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
		})

		t.Run("Patch where document not in a collection", func(t *testing.T) {
			// Create a document at /v1/db/parent/child/doc
			parentDocID := "parent"
			childCollID := "child"
			longDocID := parentDocID + "/" + childCollID + "/" + "nonexistentdoc"
			parentBody := `{"name": "parent_doc"}`
			childBody := `{"name": "child_doc"}`
			req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+parentDocID, strings.NewReader(parentBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			_, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+parentDocID+"/"+childCollID+"/", strings.NewReader(childBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			_, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}

			// Now patch the long path document
			patches := `[{"Op": "ObjectAdd", "path": "/patched", "value": true}]`
			req, err = http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+longDocID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("Expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
			}
		})

		t.Run("Transactional patch failure", func(t *testing.T) {
			// Get original doc state
			req, err := http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			originalBody, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}

			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			// A patch array where one op is valid, but the second is invalid as no such operation exists as ObjectRemove
			patches := `[
				{"Op": "ObjectSet", "path": "/age", "value": 99},
				{"Op": "ObjectRemove", "path": "/email", "value": "test@example.com"}
			]`
			req, err = http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patches))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected status %d for transactional failure, got %d", http.StatusBadRequest, resp.StatusCode)
			}

			// Verify the document was not changed (first op was rolled back)
			req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			currentBody, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}

			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			if !bytes.Equal(originalBody, currentBody) {
				t.Error("Document was modified despite transactional patch failure")
			}
		})

		t.Run("Patch document with schema validation failure", func(t *testing.T) {
			dbName := "patch_validation_db"
			docID := "patch_validation_doc"
			createTestDB(t, server.URL, dbName, token)
			docBody := `{"name": "test_patch"}`

			// Create the document
			req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("Expected status %d on create, got %d", http.StatusCreated, resp.StatusCode)
			}

			// Attempt to patch with an invalid type for "age"
			patchBody := `[{"Op": "ObjectAdd", "path": "/age", "value": "invalid_age"}]`
			req, err = http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patchBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status %d for patch validation failure, got %d", http.StatusOK, resp.StatusCode)
			}
			respBody, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}

			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			var patchResp testPatchResponse
			if err := json.Unmarshal(respBody, &patchResp); err != nil {
				t.Fatal(err)
			}
			if patchResp.PatchFailed != true {
				t.Error("Expected patch to fail validation, but it succeeded")
			}
		})

	})

	// --- POST Operations ---
	t.Run("Post one document to database", func(t *testing.T) {
		dbName := "post_one_db"
		createTestDB(t, server.URL, dbName, token)
		docBody := `{"name": "posted_doc"}`
		req, err := http.NewRequest("POST", server.URL+"/v1/"+dbName+"/", strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d, got %d", http.StatusCreated, resp.StatusCode)
		}
	})

	t.Run("Post many documents to database", func(t *testing.T) {
		dbName := "post_many_db"
		createTestDB(t, server.URL, dbName, token)
		for i := 0; i < 5; i++ {
			docBody := fmt.Sprintf(`{"name": "posted_doc_%d"}`, i)
			req, err := http.NewRequest("POST", server.URL+"/v1/"+dbName+"/", strings.NewReader(docBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			if resp.StatusCode != http.StatusCreated {
				t.Errorf("Expected status %d, got %d", http.StatusCreated, resp.StatusCode)
			}
		}
	})

	t.Run("Post document to a database without authorization", func(t *testing.T) {
		dbName := "post_auth_db"
		createTestDB(t, server.URL, dbName, token)
		docBody := `{"name": "unauthorized_post"}`
		req, err := http.NewRequest("POST", server.URL+"/v1/"+dbName, strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		// No Authorization header
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	t.Run("Post document to collection", func(t *testing.T) {
		dbName := "post_collection_db"
		createTestDB(t, server.URL, dbName, token)
		docBody := `{"name": "collection_post"}`
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/doc1", strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d, got %d", http.StatusCreated, resp.StatusCode)
		}

		req, err = http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/doc1/coll1/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d for collection creation, got %d", http.StatusCreated, resp.StatusCode)
		}

		req, err = http.NewRequest("POST", server.URL+"/v1/"+dbName+"/doc1/coll1/", strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status %d, got %d", http.StatusCreated, resp.StatusCode)
		}

		//check it exists
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName+"/doc1/coll1/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for collection listing, got %d", http.StatusOK, resp.StatusCode)
		}
		var collResp []testDocumentResponse
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &collResp)
		if err != nil {
			t.Fatal(err)
		}
		if len(collResp) != 1 {
			t.Errorf("Expected 1 document in collection, found %d", len(collResp))
		}

	})

	// --- Deletion Operations ---
	t.Run("Delete database", func(t *testing.T) {
		dbName := "delete_db"
		createTestDB(t, server.URL, dbName, token)

		// Delete the database
		req, err := http.NewRequest("DELETE", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("Expected status %d for delete database, got %d", http.StatusNoContent, resp.StatusCode)
		}

		// Verify deletion
		req, err = http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status %d after deleting database, got %d", http.StatusNotFound, resp.StatusCode)
		}
	})

	t.Run("Delete collection", func(t *testing.T) {
		dbName := "delete_collection_db"
		docID := "doc1"
		collName := "coll1"
		createTestDB(t, server.URL, dbName, token)

		// Create document and collection
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"doc"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		http.DefaultClient.Do(req)

		req, err = http.NewRequest("PUT", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		http.DefaultClient.Do(req)

		// Delete the collection
		req, err = http.NewRequest("DELETE", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("Expected status %d for delete collection, got %d", http.StatusNoContent, resp.StatusCode)
		}

		// Verify deletion
		req, err = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status %d for getting deleted collection, got %d", http.StatusNotFound, resp.StatusCode)
		}
	})

	t.Run("Delete collection that doesn't exist", func(t *testing.T) {
		dbName := "delete_nonexistent_coll_db"
		docID := "doc1"
		createTestDB(t, server.URL, dbName, token)

		// Create document
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"doc"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		http.DefaultClient.Do(req)

		// Attempt to delete non-existent collection
		req, err = http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/"+docID+"/nonexistentcoll/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status %d for deleting non-existent collection, got %d", http.StatusNotFound, resp.StatusCode)
		}
	})

	// -- Get Collection Operations ---
	t.Run("Get collection documents", func(t *testing.T) {
		dbName := "get_collection_db"
		docID := "doc1"
		collName := "coll1"
		createTestDB(t, server.URL, dbName, token)

		// Create document and collection
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"doc"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		http.DefaultClient.Do(req)

		req, err = http.NewRequest("PUT", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		http.DefaultClient.Do(req)

		// Add documents to collection
		for i := 0; i < 3; i++ {
			docBody := fmt.Sprintf(`{"name": "coll_doc_%d"}`, i)
			req, err := http.NewRequest("PUT", server.URL+fmt.Sprintf("/v1/%s/%s/%s/%d", dbName, docID, collName, i), strings.NewReader(docBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			http.DefaultClient.Do(req)
		}
		// Get collection documents
		req, err = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for getting collection documents, got %d", http.StatusOK, resp.StatusCode)
		}

		var collResp []testDocumentResponse
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &collResp)
		if err != nil {
			t.Fatal(err)
		}
		if len(collResp) != 3 {
			t.Errorf("Expected 3 documents in collection, found %d", len(collResp))
		}

		req, err = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/%s/%s/nonexistentcoll/", dbName, docID), nil) // non-existent collection
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected status %d for getting non-existent collection, got %d", http.StatusNotFound, resp.StatusCode)
		}

	})

	t.Run("Get collection with different interval parameters", func(t *testing.T) {
		dbName := "get_collection_interval_db"
		docID := "doc1"
		collName := "coll1"
		createTestDB(t, server.URL, dbName, token)

		// Create document and collection
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(`{"name":"doc"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		http.DefaultClient.Do(req)

		req, err = http.NewRequest("PUT", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		http.DefaultClient.Do(req)

		// Add documents to collection
		docIDs := []string{"a", "b", "c", "d", "e"}
		for _, id := range docIDs {
			docBody := fmt.Sprintf(`{"name": "coll_doc_%s"}`, id)
			req, err := http.NewRequest("PUT", server.URL+fmt.Sprintf("/v1/%s/%s/%s/doc-%s", dbName, docID, collName, id), strings.NewReader(docBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			http.DefaultClient.Do(req)
		}

		// Get collection documents with interval (b,d)
		req, err = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q := req.URL.Query()
		q.Set("interval", "[doc-b,doc-d]")
		req.URL.RawQuery = q.Encode()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for getting collection documents with interval, got %d", http.StatusOK, resp.StatusCode)
		}

		var collResp []testDocumentResponse
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &collResp)
		if err != nil {
			t.Fatal(err)
		}
		expectedCount := 3 // doc-b, doc-c, doc-d
		if len(collResp) != expectedCount {
			t.Errorf("Expected %d documents in collection for interval query, found %d", expectedCount, len(collResp))
		}

		// Get collection documents with interval that yields no results
		req, err = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query()
		q.Set("interval", "[doc-x,doc-z]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for getting collection documents with interval yielding no results, got %d", http.StatusOK, resp.StatusCode)
		}

		collResp = nil
		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &collResp)
		if err != nil {
			t.Fatal(err)
		}
		expectedCount = 0
		if len(collResp) != expectedCount {
			t.Errorf("Expected %d documents in collection for interval query yielding no results, found %d", expectedCount, len(collResp))
		}

		// Get collection documents with inverted interval (b,d)
		req, err = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query()
		q.Set("interval", "[doc-d,doc-b]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for getting collection documents with inverted interval, got %d", http.StatusOK, resp.StatusCode)
		}

		collResp = nil
		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &collResp)
		if err != nil {
			t.Fatal(err)
		}
		expectedCount = 0
		if len(collResp) != expectedCount {
			t.Errorf("Expected %d documents in collection for inverted interval query, found %d", expectedCount, len(collResp))
		}

		// Get collection with default [,] interval (all documents)
		req, err = http.NewRequest("GET", server.URL+fmt.Sprintf("/v1/%s/%s/%s/", dbName, docID, collName), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		q = req.URL.Query()
		q.Set("interval", "[,]")
		req.URL.RawQuery = q.Encode()
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		defer func() {
			if err := resp.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status %d for getting collection documents with default interval, got %d", http.StatusOK, resp.StatusCode)
		}

		collResp = nil
		body, err = io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		err = json.Unmarshal(body, &collResp)
		if err != nil {
			t.Fatal(err)
		}
		expectedCount = len(docIDs)
		if len(collResp) != expectedCount {
			t.Errorf("Expected %d documents in collection for default interval query, found %d", expectedCount, len(collResp))
		}
	})

}

// TestConcurrentSystemIntegration contains the test cases for concurrent operations.
func TestConcurrentSystemIntegration(t *testing.T) {
	schemaFile, tokenFile, cleanup := setupTestFiles(t)
	defer cleanup()

	server := setupTestServer(t, schemaFile, tokenFile)
	defer server.Close()

	// Login to get a token for testing
	loginBody := `{"username": "testuser"}`
	req, err := http.NewRequest("POST", server.URL+"/auth", strings.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Login failed with status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	var tokenResponse testTokenResponse
	err = json.Unmarshal(body, &tokenResponse)
	if err != nil {
		t.Fatal(err)
	}
	token := tokenResponse.Token

	// Create a database for all concurrent tests
	dbName := "concurrentdb"
	createTestDB(t, server.URL, dbName, token)

	t.Run("Concurrent PUTS (create)", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("doc-%d", i)
				docBody := fmt.Sprintf(`{"name": "user-%d"}`, i)
				req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error creating document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusCreated {
					t.Errorf("expected status 201, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("Concurrent PUTS (overwrite)", func(t *testing.T) {
		docID := "overwrite-doc"
		docBody := `{"name": "original"}`
		req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()

		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docBody := fmt.Sprintf(`{"name": "overwrite-%d"}`, i)
				req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error overwriting document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("expected status 200, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("Concurrent GETS", func(t *testing.T) {
		docID := "get-doc"
		docBody := `{"name": "test-get"}`
		req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()

		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error getting document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("expected status 200, got %d", resp.StatusCode)
				}
			}()
		}
		wg.Wait()
	})

	t.Run("Concurrent PATCHS to different documents", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			docID := fmt.Sprintf("patch-diff-doc-%d", i)
			docBody := fmt.Sprintf(`{"name": "patch-me-%d"}`, i)
			req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, _ := http.DefaultClient.Do(req)
			resp.Body.Close()
		}

		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("patch-diff-doc-%d", i)
				patchBody := `[{"Op": "ObjectAdd", "path": "/age", "value": 30}]`
				req, _ := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patchBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error patching document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("expected status 200, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("Concurrent PATCHS to same document", func(t *testing.T) {
		docID := "patch-same-doc"
		docBody := `{"name": "patch-me-same"}`
		req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()

		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				patchBody := fmt.Sprintf(`[{"Op": "ObjectAdd", "path": "/field-%d", "value": "value-%d"}]`, i, i)
				req, _ := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patchBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error patching document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("expected status 200, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("Concurrent PUTS followed by Concurrent DELETES", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("put-delete-doc-%d", i)
				docBody := fmt.Sprintf(`{"name": "put-delete-%d"}`, i)
				req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, _ := http.DefaultClient.Do(req)
				resp.Body.Close()
			}(i)
		}
		wg.Wait()

		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("put-delete-doc-%d", i)
				req, _ := http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/"+docID, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error deleting document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusNoContent {
					t.Errorf("expected status 204, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("Concurrent PUTS followed by Concurrent GETS", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("put-get-doc-%d", i)
				docBody := fmt.Sprintf(`{"name": "put-get-%d"}`, i)
				req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, _ := http.DefaultClient.Do(req)
				resp.Body.Close()
			}(i)
		}
		wg.Wait()

		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("put-get-doc-%d", i)
				req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error getting document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Errorf("expected status 200, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("Concurrent POSTS", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				docBody := fmt.Sprintf(`{"name": "post-doc-%d"}`, i)
				req, _ := http.NewRequest("POST", server.URL+"/v1/"+dbName+"/", strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("error posting document: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusCreated {
					t.Errorf("expected status 201, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("ConcurrentPUTsAndGETs", func(t *testing.T) {
		dbName := "concurrent_put_get_db"
		createTestDB(t, server.URL, dbName, token)

		const numDocs = 10
		const numWorkers = 20
		var wg sync.WaitGroup

		for i := 0; i < numWorkers; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				docID := fmt.Sprintf("user%d", id%numDocs)

				// PUT
				doc := fmt.Sprintf(`{"name":"User%d","age":%d}`, id, 20+id)
				req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(doc))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err == nil {
					resp.Body.Close()
				}

				// GET
				req, _ = http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				resp, err = http.DefaultClient.Do(req)
				if err == nil {
					io.ReadAll(resp.Body)
					resp.Body.Close()
				}
			}(i)
		}
		wg.Wait()
	})

	t.Run("ConcurrentPATCHesAndGETs", func(t *testing.T) {
		dbName := "concurrent_patch_get_db"
		createTestDB(t, server.URL, dbName, token)

		// Create base docs
		for i := 0; i < 5; i++ {
			docID := fmt.Sprintf("doc%d", i)
			body := fmt.Sprintf(`{"name":"doc%d","age":%d}`, i, i+20)
			req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			http.DefaultClient.Do(req)
		}

		const numWorkers = 20
		var wg sync.WaitGroup

		for i := 0; i < numWorkers; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				docID := fmt.Sprintf("doc%d", id%5)

				// PATCH
				patch := fmt.Sprintf(`[{"Op": "ObjectAdd", "path": "/email", "value": "user%d@example.com"}]`, id)
				req, _ := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patch))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err == nil {
					resp.Body.Close()
				}

				// GET
				req, _ = http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				resp, err = http.DefaultClient.Do(req)
				if err == nil {
					io.ReadAll(resp.Body)
					resp.Body.Close()
				}
			}(i)
		}
		wg.Wait()
	})

	// Test case for concurrent PUTS and a Database GET
	t.Run("ConcurrentPUTsAndCollectionGET", func(t *testing.T) {
		dbName := "concurrent_puts_get_db"
		createTestDB(t, server.URL, dbName, token)

		const numPuts = 10
		var wg sync.WaitGroup
		wg.Add(numPuts)

		// Start several goroutines to perform PUT requests concurrently
		for i := 0; i < numPuts; i++ {
			go func(docID int) {
				defer wg.Done()
				docBody := fmt.Sprintf(`{"name":"put_doc_%d"}`, docID)
				req, _ := http.NewRequest("PUT", fmt.Sprintf("%s/v1/%s/doc%d", server.URL, dbName, docID), strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("Concurrent PUT for doc%d failed: %v", docID, err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusCreated {
					t.Errorf("Expected status 201 for doc%d, but got %d", docID, resp.StatusCode)
				}
			}(i)
		}

		// In parallel, perform a GET request on the database
		var collectionResp []testDocumentResponse
		go func() {
			req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("Collection GET failed: %v", err)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("Expected status 200 for database GET, but got %d", resp.StatusCode)
				return
			}
			body, _ := io.ReadAll(resp.Body)
			json.Unmarshal(body, &collectionResp)
		}()

		wg.Wait() // Wait for all PUT requests to complete

		// After all PUTs are done, get the final state of the database
		req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		finalResp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Final database GET failed: %v", err)
		}
		defer finalResp.Body.Close()

		var finalCollection []testDocumentResponse
		finalBody, _ := io.ReadAll(finalResp.Body)
		json.Unmarshal(finalBody, &finalCollection)

		if len(finalCollection) != numPuts {
			t.Errorf("Expected %d documents in the database, but found %d", numPuts, len(finalCollection))
		}
	})

	// Test case for concurrent POSTS (simulated with PUTs) and a database GET
	t.Run("ConcurrentPOSTsAndCollectionGET", func(t *testing.T) {
		dbName := "concurrent_posts_get_db"
		createTestDB(t, server.URL, dbName, token)

		const numPosts = 10
		var wg sync.WaitGroup
		wg.Add(numPosts)

		// Using PUT to simulate POST with unique IDs
		for i := 0; i < numPosts; i++ {
			go func(docID int) {
				defer wg.Done()
				// Generate a unique document ID for each "POST"
				docName := fmt.Sprintf("post_doc_%d", docID)
				docBody := fmt.Sprintf(`{"name":"%s"}`, docName)
				req, _ := http.NewRequest("PUT", fmt.Sprintf("%s/v1/%s/%s", server.URL, dbName, docName), strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("Concurrent POST for %s failed: %v", docName, err)
					return
				}
				defer resp.Body.Close()
			}(i)
		}

		// Concurrently get the database
		go func() {
			req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Logf("Concurrent database GET during POSTs failed (which is acceptable): %v", err)
			} else {
				defer resp.Body.Close()
			}
		}()

		wg.Wait()

		// Final check
		req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		finalResp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Final database GET failed: %v", err)
		}
		defer finalResp.Body.Close()

		var finalCollection []testDocumentResponse
		finalBody, _ := io.ReadAll(finalResp.Body)
		json.Unmarshal(finalBody, &finalCollection)

		if len(finalCollection) != numPosts {
			t.Errorf("Expected %d documents from concurrent POSTs, but found %d", numPosts, len(finalCollection))
		}
	})

	t.Run("Concurrent either PUT (create) or PUT (overwrite) operations", func(t *testing.T) {
		dbName := "concurrent_either_put_db"
		createTestDB(t, server.URL, dbName, token)

		const numOps = 20
		var wg sync.WaitGroup
		wg.Add(numOps)

		for i := 0; i < numOps; i++ {
			go func(i int) {
				defer wg.Done()
				docID := "eitherputdoc" // same document ID for both operations
				var docBody string
				if i%2 == 0 {
					docBody = fmt.Sprintf(`{"name":"EitherPut-%d"}`, i)
				} else {
					docBody = fmt.Sprintf(`{"name":"EitherPut-Overwrite-%d"}`, i)
				}
				req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Errorf("Either PUT operation failed: %v", err)
					return
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
					t.Errorf("Expected status 200 or 201, got %d", resp.StatusCode)
				}
			}(i)
		}
		wg.Wait()

		// Final verification
		req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName+"/eitherputdoc", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		finalResp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Final GET for either PUT document failed: %v", err)
		}
		defer finalResp.Body.Close()

		if finalResp.StatusCode != http.StatusOK {
			t.Fatalf("Expected status 200 for final GET, got %d", finalResp.StatusCode)
		}

		body, _ := io.ReadAll(finalResp.Body)
		var docResp testDocumentResponse
		json.Unmarshal(body, &docResp)

		if !strings.HasPrefix(docResp.Doc.Name, "EitherPut") {
			t.Errorf("Unexpected document name after concurrent either PUT operations: %s", docResp.Doc.Name)
		}
	})

	t.Run("Concurrent either PATCH (modify) or DELETE operations", func(t *testing.T) {
		dbName := "concurrent_either_patch_delete_db"
		createTestDB(t, server.URL, dbName, token)

		// Create multiple documents to operate on
		for i := 0; i < 20; i++ {
			docID := fmt.Sprintf("doc-%d", i)
			docBody := fmt.Sprintf(`{"name":"Doc-%d"}`, i)
			req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			http.DefaultClient.Do(req)
		}

		const numOps = 20
		var wg sync.WaitGroup
		wg.Add(numOps)

		for i := 0; i < numOps; i++ {
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("doc-%d", i) // operate on the same set of documents
				if i%2 == 0 {
					// PATCH operation
					patchBody := `[{"Op": "ObjectAdd", "path": "/age", "value": 2}]`
					req, _ := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patchBody))
					req.Header.Set("Authorization", "Bearer "+token)
					req.Header.Set("Content-Type", "application/json")
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Errorf("Either PATCH operation failed: %v", err)
						return
					}
					defer resp.Body.Close()
					if resp.StatusCode != http.StatusOK {
						t.Errorf("Expected status 200 for PATCH, got %d", resp.StatusCode)
					}
				} else {
					// DELETE operation
					req, _ := http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/"+docID, nil)
					req.Header.Set("Authorization", "Bearer "+token)
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Errorf("Either DELETE operation failed: %v", err)
						return
					}
					defer resp.Body.Close()
					if resp.StatusCode != http.StatusNoContent {
						t.Errorf("Expected status 204 for DELETE, got %d", resp.StatusCode)
					}
				}
			}(i)
		}
		wg.Wait()

		// Final verification
		for i := 0; i < 20; i++ {
			docID := fmt.Sprintf("doc-%d", i)
			req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			finalResp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("Final GET for document %s failed: %v", docID, err)
			}
			defer finalResp.Body.Close()

			if i%2 == 0 {
				// Should exist and have been patched
				if finalResp.StatusCode != http.StatusOK {
					t.Errorf("Expected status 200 for document %s, got %d", docID, finalResp.StatusCode)
				} else {
					body, _ := io.ReadAll(finalResp.Body)
					var docResp testDocumentResponse
					json.Unmarshal(body, &docResp)
					if docResp.Doc.Age != 2 {
						t.Errorf("Expected age 2 for patched document %s, got %d", docID, docResp.Doc.Age)
					}
				}
			} else {
				// Should have been deleted
				if finalResp.StatusCode != http.StatusNotFound {
					t.Errorf("Expected status 404 for deleted document %s, got %d", docID, finalResp.StatusCode)
				}
			}
		}
	})

	t.Run("Concurrent either PATCH (modify) or PUT (overwrite) operations or DELETE", func(t *testing.T) {
		dbName := "concurrent_either_patch_put_delete_db"
		createTestDB(t, server.URL, dbName, token)

		// Create multiple documents to operate on
		for i := 0; i < 30; i++ {
			docID := fmt.Sprintf("doc-%d", i)
			docBody := fmt.Sprintf(`{"name":"Doc-%d"}`, i)
			req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			http.DefaultClient.Do(req)
		}

		const numOps = 30
		var wg sync.WaitGroup
		wg.Add(numOps)

		for i := 0; i < numOps; i++ {
			go func(i int) {
				defer wg.Done()
				docID := fmt.Sprintf("doc-%d", i) // operate on the same set of documents
				switch i % 3 {
				case 0:
					// PATCH operation
					patchBody := `[{"Op": "ObjectAdd", "path": "/age", "value": 3}]`
					req, _ := http.NewRequest("PATCH", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(patchBody))
					req.Header.Set("Authorization", "Bearer "+token)
					req.Header.Set("Content-Type", "application/json")
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Errorf("Either PATCH operation failed: %v", err)
						return
					}
					defer resp.Body.Close()
					if resp.StatusCode != http.StatusOK {
						t.Errorf("Expected status 200 for PATCH, got %d", resp.StatusCode)
					}
				case 1:
					// PUT operation
					docBody := fmt.Sprintf(`{"name":"Doc-Overwrite-%d"}`, i)
					req, _ := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
					req.Header.Set("Authorization", "Bearer "+token)
					req.Header.Set("Content-Type", "application/json")
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Errorf("Either PUT operation failed: %v", err)
						return
					}
					defer resp.Body.Close()
					if resp.StatusCode != http.StatusOK {
						t.Errorf("Expected status 200 for PUT, got %d", resp.StatusCode)
					}
				default:
					// DELETE operation
					req, _ := http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/"+docID, nil)
					req.Header.Set("Authorization", "Bearer "+token)
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Errorf("Either DELETE operation failed: %v", err)
						return
					}
					defer resp.Body.Close()
					if resp.StatusCode != http.StatusNoContent {
						t.Errorf("Expected status 204 for DELETE, got %d", resp.StatusCode)
					}
				}
			}(i)
		}
		wg.Wait()

		// Final verification
		for i := 0; i < 30; i++ {
			docID := fmt.Sprintf("doc-%d", i)
			req, _ := http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			finalResp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("Final GET for document %s failed: %v", docID, err)
			}
			defer finalResp.Body.Close()

			switch i % 3 {
			case 0:
				// Should exist and have been patched
				if finalResp.StatusCode != http.StatusOK {
					t.Errorf("Expected status 200 for document %s, got %d", docID, finalResp.StatusCode)
				} else {
					body, _ := io.ReadAll(finalResp.Body)
					var docResp testDocumentResponse
					json.Unmarshal(body, &docResp)
					if docResp.Doc.Age != 3 {
						t.Errorf("Expected age 3 for patched document %s, got %d", docID, docResp.Doc.Age)
					}
				}
			case 1:
				// Should exist and have been overwritten
				if finalResp.StatusCode != http.StatusOK {
					t.Errorf("Expected status 200 for document %s, got %d", docID, finalResp.StatusCode)
				} else {
					body, _ := io.ReadAll(finalResp.Body)
					var docResp testDocumentResponse
					json.Unmarshal(body, &docResp)
					if !strings.HasPrefix(docResp.Doc.Name, "Doc-Overwrite") {
						t.Errorf("Unexpected document name for overwritten document %s: %s", docID, docResp.Doc.Name)
					}
				}
			default:
				// Should have been deleted
				if finalResp.StatusCode != http.StatusNotFound {
					t.Errorf("Expected status 404 for deleted document %s, got %d", docID, finalResp.StatusCode)
				}
			}
		}
	})
}

func TestSSE(t *testing.T) {
	schemaFile, tokenFile, cleanup := setupTestFiles(t)
	defer cleanup()

	server := setupTestServer(t, schemaFile, tokenFile)
	defer server.Close()

	// Login to get a token for testing
	loginBody := `{"username": "testuser"}`
	req, err := http.NewRequest("POST", server.URL+"/auth", strings.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Login failed with status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	var tokenResponse testTokenResponse
	err = json.Unmarshal(body, &tokenResponse)
	if err != nil {
		t.Fatal(err)
	}
	token := tokenResponse.Token

	// Create a database for SSE tests
	dbName := "ssedb"
	createTestDB(t, server.URL, dbName, token)

	t.Run("SSE Document Updates", func(t *testing.T) {
		docID := "ssedoc"
		docBody := `{"name": "sse-test"}`
		req, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(docBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		// Connect to SSE endpoint
		sseReq, err := http.NewRequest("GET", server.URL+"/v1/"+dbName+"/"+docID, nil)
		if err != nil {
			t.Fatal(err)
		}
		sseReq.Header.Set("Authorization", "Bearer "+token)
		q := sseReq.URL.Query()
		q.Set("mode", "subscribe")
		sseReq.URL.RawQuery = q.Encode()

		client := http.Client{}

		sseResp, err := client.Do(sseReq)
		if err != nil {
			t.Fatal(err)
		}
		defer sseResp.Body.Close()

		if sseResp.StatusCode != http.StatusOK {
			t.Fatalf("SSE connection failed with status %d", sseResp.StatusCode)
		}

		reader := bufio.NewReader(sseResp.Body)

		// Read initial event
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		// Check the initial line contains the following "event: update"
		if !strings.HasPrefix(line, "event: update") {
			t.Fatalf("Expected event: update, got: %s", line)
		}

		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "data: {\"path\":\"/ssedoc\",\"doc\":{\"name\":\"sse-test\"}") { // want to see the document data
			t.Fatalf("Expected data line, got: %s", line)
		}

		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "id: ") {
			t.Fatalf("Expected updated id line, got: %s", line)
		}

		line, err = reader.ReadString('\n') // read the empty line after data
		if err != nil {
			t.Fatal(err)
		}

		// Now, update the document to trigger another SSE event
		updatedDocBody := `{"name": "sse-updated"}`
		updateReq, err := http.NewRequest("PUT", server.URL+"/v1/"+dbName+"/"+docID, strings.NewReader(updatedDocBody))
		if err != nil {
			t.Fatal(err)
		}
		updateReq.Header.Set("Authorization", "Bearer "+token)
		updateReq.Header.Set("Content-Type", "application/json")
		updateResp, err := http.DefaultClient.Do(updateReq)
		if err != nil {
			t.Fatal(err)
		}
		updateResp.Body.Close()

		// Read the next SSE event
		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "event: update") {
			t.Fatalf("Expected event: update after document update, got: %s", line)
		}

		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "data: {\"path\":\"/ssedoc\",\"doc\":{\"name\":\"sse-updated\"}") {
			t.Fatalf("Expected updated data line, got: %s", line)
		}

		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "id: ") {
			t.Fatalf("Expected updated id line, got: %s", line)
		}

		line, err = reader.ReadString('\n') // read the empty line after data
		if err != nil {
			t.Fatal(err)
		}

		// Now, delete the document to trigger a delete SSE event
		deleteReq, err := http.NewRequest("DELETE", server.URL+"/v1/"+dbName+"/"+docID, nil)
		if err != nil {
			t.Fatal(err)
		}
		deleteReq.Header.Set("Authorization", "Bearer "+token)
		deleteResp, err := http.DefaultClient.Do(deleteReq)
		if err != nil {
			t.Fatal(err)
		}
		deleteResp.Body.Close()

		// Read the delete SSE event
		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "event: delete") {
			t.Fatalf("Expected event: delete after document deletion, got: %s", line)
		}

		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "data: \"/ssedoc\"") {
			t.Fatalf("Expected delete data line, got: %s", line)
		}

		line, err = reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "id: ") {
			t.Fatalf("Expected updated id line, got: %s", line)
		}

		line, err = reader.ReadString('\n') // read the empty line after data
		if err != nil {
			t.Fatal(err)
		}
	})
}
