package requests

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleGetDatabase(t *testing.T) {
	tests := []struct {
		name         string
		dbName       string
		putBeforeGet bool
		wantStatus   int
		wantContains string
	}{
		{
			name:         "missing database name",
			dbName:       "",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad path: // not allowed",
		},
		{
			name:         "path contains slash (not handled by handlePutDatabase)",
			dbName:       "foo/bar",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad resource path",
		},
		{
			name:         "database name contains slash",
			dbName:       "foo%2Fbar", // foo/bar
			putBeforeGet: true,
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad resource path",
		},
		{
			name:         "database name contains space",
			dbName:       "foo%20bar", // foo bar
			putBeforeGet: true,
			wantStatus:   http.StatusOK,
			wantContains: "[]",
		},
		{
			name:         "nonexistent",
			dbName:       "nonexistent_name",
			putBeforeGet: false,
			wantStatus:   http.StatusNotFound,
			wantContains: "not found",
		},
		{
			name:         "existent",
			dbName:       "existent_name",
			putBeforeGet: true,
			wantStatus:   http.StatusOK,
			wantContains: "[]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rh := setUpRequestHandler()
			handler := New(rh)

			if tt.putBeforeGet {
				putRequest := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName, nil)
				putRequest = addAuth(putRequest)
				handler.ServeHTTP(httptest.NewRecorder(), putRequest)
			}

			req := httptest.NewRequest(http.MethodGet, "/v1/"+tt.dbName+"/", nil)
			req = addAuth(req)
			rr := httptest.NewRecorder()

			t.Log("Hitting ", req.URL.Path, "[", req.URL, "]")
			handler.ServeHTTP(rr, req)
			t.Log("HTTP pattern hit: ", req.Pattern)

			res := rr.Result()
			defer func() {
				if err := res.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("got status %d, want %d", res.StatusCode, tt.wantStatus)
			}

			body := rr.Body.String()
			if !strings.Contains(body, tt.wantContains) {
				t.Errorf("response body = %q, want substring %q", body, tt.wantContains)
			}
		})
	}

	t.Run("put and query documents", func(t *testing.T) {
		rh := setUpRequestHandler()
		handler := New(rh)

		putDbRequest := httptest.NewRequest(http.MethodPut, "/v1/db", nil)
		putDbRequest = addAuth(putDbRequest)
		handler.ServeHTTP(httptest.NewRecorder(), putDbRequest)

		testDocs := []struct {
			path string
			body string
		}{
			{"doc1", `{"id": 1, "name": "First"}`},
			{"doc2", `{"id": 2, "name": "Second"}`},
			{"doc3", `{"id": 3, "name": "Third"}`},
		}

		// Put all documents
		for _, doc := range testDocs {
			putBody := strings.NewReader(doc.body) // TODO: replace with real marshalling
			putRequest := httptest.NewRequest(http.MethodPut, "/v1/db/"+doc.path, putBody)
			putRequest = addAuth(putRequest)
			putRequest.Header.Set("Content-Type", "application/json")
			putResponse := httptest.NewRecorder()

			handler.ServeHTTP(putResponse, putRequest)

			if putResponse.Code != http.StatusCreated {
				t.Fatalf("failed to create document %s: got status %d", doc.path, putResponse.Code)
			}
		}

		// Get the database structure
		req := httptest.NewRequest(http.MethodGet, "/v1/db/", nil)
		req = addAuth(req)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		res := rr.Result()
		defer func() {
			if err := res.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		if res.StatusCode != http.StatusOK {
			t.Fatalf("failed to get database: got status %d", rr.Code)
		}

		body := rr.Body.String()

		// Validate JSON structure
		var docs []map[string]interface{}
		if err := json.Unmarshal([]byte(body), &docs); err != nil {
			t.Errorf("response body should be valid JSON array: %v", err)
			return
		}

		if len(docs) != len(testDocs) {
			t.Errorf("expected %d documents, got %d", len(testDocs), len(docs))
		}

		for i, doc := range docs {
			// Check required fields exist
			if _, ok := doc["path"]; !ok {
				t.Errorf("document %d missing 'path' field", i)
			}
			if _, ok := doc["doc"]; !ok {
				t.Errorf("document %d missing 'doc' field", i)
			}
			if _, ok := doc["meta"]; !ok {
				t.Errorf("document %d missing 'meta' field", i)
			}

			// Validate meta structure
			if meta, ok := doc["meta"].(map[string]interface{}); ok {
				requiredMetaFields := []string{"createdBy", "createdAt", "lastModifiedBy", "lastModifiedAt"}
				for _, field := range requiredMetaFields {
					if _, exists := meta[field]; !exists {
						t.Errorf("document %d meta missing required field '%s'", i, field)
					}
				}
			}
		}
	})
}
