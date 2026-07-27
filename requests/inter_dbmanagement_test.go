package requests

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlePutDatabase(t *testing.T) {
	tests := []struct {
		name         string
		dbName       string
		wantStatus   int
		wantContains string
	}{
		{
			name:         "missing database name",
			dbName:       "",
			wantStatus:   http.StatusBadGateway,
			wantContains: "Bad Gateway",
		},
		{
			name:         "path contains slash (not handled by handlePutDatabase)",
			dbName:       "foo/bar",
			wantStatus:   http.StatusBadRequest,
			wantContains: "content type must be application/json",
		},
		{
			name:         "database name contains only slash",
			dbName:       "%2F", // /
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad path: // not allowed",
		},
		{
			name:         "database name contains slash",
			dbName:       "foo%2Fbar", // foo/bar
			wantStatus:   http.StatusBadRequest,
			wantContains: "content type must be application/json",
		},
		{
			name:         "database name contains space",
			dbName:       "foo%20bar", // foo bar
			wantStatus:   http.StatusCreated,
			wantContains: stringifyJSON(uri{Uri: "/v1/foo bar"}),
		},
		{
			name:         "success",
			dbName:       "good_name",
			wantStatus:   http.StatusCreated,
			wantContains: stringifyJSON(uri{Uri: "/v1/good_name"}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rh := setUpRequestHandler()
			handler := New(rh)

			req := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName, nil)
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

	t.Run("multiple databases with same name", func(t *testing.T) {
		rh := setUpRequestHandler()
		handler := New(rh)

		// first PUT
		req := httptest.NewRequest(http.MethodPut, "/v1/nonunique", nil)
		req = addAuth(req)
		rr := httptest.NewRecorder()

		t.Log("Hitting ", req.URL.Path, "[", req.URL, "]")
		handler.ServeHTTP(rr, req)
		t.Log("HTTP pattern hit: ", req.Pattern)

		res := rr.Result()
		// defer res.Body.Close()
		defer func() {
			if err := res.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCode := http.StatusCreated
		if res.StatusCode != expectedCode {
			t.Errorf("got status %d, want %d", res.StatusCode, expectedCode)
		}

		expectedBody := stringifyJSON(uri{Uri: "/v1/nonunique"})
		body := rr.Body.String()
		if !strings.Contains(body, expectedBody) {
			t.Errorf("response body = %q, want substring %q", body, expectedBody)
		}

		// second PUT
		req = httptest.NewRequest(http.MethodPut, "/v1/nonunique", nil)
		req = addAuth(req)
		rr = httptest.NewRecorder()

		t.Log("Hitting ", req.URL.Path, "[", req.URL, "]")
		handler.ServeHTTP(rr, req)
		t.Log("HTTP pattern hit: ", req.Pattern)

		nextRes := rr.Result()
		// defer nextRes.Body.Close()
		defer func() {
			if err := nextRes.Body.Close(); err != nil {
				slog.Error("Error closing response body", "Error", err)
			}
		}()

		expectedCode = http.StatusBadRequest
		if nextRes.StatusCode != expectedCode {
			t.Errorf("got status %d, want %d", nextRes.StatusCode, expectedCode)
		}

		expectedBody = "unable to create nonunique: exists"
		body = rr.Body.String()
		if !strings.Contains(body, expectedBody) {
			t.Errorf("response body = %q, want substring %q", body, expectedBody)
		}
	})
}

func TestHandleDeleteDatabase(t *testing.T) {
	tests := []struct {
		name         string
		dbName       string
		setupDB      bool
		setupDocs    bool
		wantStatus   int
		wantContains string
	}{
		{
			name:       "delete existing empty database",
			dbName:     "testdb",
			setupDB:    true,
			setupDocs:  false,
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "delete database with docs",
			dbName:     "testdb",
			setupDB:    true,
			setupDocs:  true,
			wantStatus: http.StatusNoContent,
		},
		{
			name:         "delete nonexistent database",
			dbName:       "nonexistent",
			setupDB:      false,
			setupDocs:    false,
			wantStatus:   http.StatusNotFound,
			wantContains: "not found",
		},
		{
			name:         "delete database with empty name",
			dbName:       "",
			setupDB:      false,
			setupDocs:    false,
			wantStatus:   http.StatusBadGateway,
			wantContains: "Bad Gateway",
		},
		{
			// FIXME: test currently fails. should be fixed by fix-pathparsing branch
			name:         "delete database with slash in name", // not handled by handleDeleteDatabase
			dbName:       "db%2Fbar",                           // db/bar
			setupDB:      false,
			setupDocs:    false,
			wantStatus:   http.StatusNotFound,
			wantContains: "",
		},
		{
			name:       "delete database with special characters",
			dbName:     "%25test-db_123%25", // %test-db_123%
			setupDB:    true,
			setupDocs:  false,
			wantStatus: http.StatusNoContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rh := setUpRequestHandler()
			handler := New(rh)

			// Setup database if needed
			if tt.setupDB {
				putDbRequest := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName, nil)
				putDbRequest = addAuth(putDbRequest)
				handler.ServeHTTP(httptest.NewRecorder(), putDbRequest)

				// Setup documents if needed
				if tt.setupDocs {
					testDocs := []struct {
						path string
						body string
					}{
						{"doc1", `{"name": "test1"}`},
						{"doc2", `{"name": "test2"}`},
						{"doc3", `{"name": "test3"}`},
					}

					for _, doc := range testDocs {
						putBody := strings.NewReader(doc.body)
						putRequest := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName+"/"+doc.path, putBody)
						putRequest = addAuth(putRequest)
						putRequest.Header.Set("Content-Type", "application/json")
						handler.ServeHTTP(httptest.NewRecorder(), putRequest)
					}
				}
			}

			// Delete the database
			req := httptest.NewRequest(http.MethodDelete, "/v1/"+tt.dbName, nil)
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
			if tt.wantContains != "" && !strings.Contains(body, tt.wantContains) {
				t.Errorf("response body = %q, want substring %q", body, tt.wantContains)
			}

			if res.StatusCode == http.StatusNoContent {
				getReq := httptest.NewRequest(http.MethodGet, "/v1/"+tt.dbName+"/", nil)
				getReq = addAuth(getReq)
				getResp := httptest.NewRecorder()
				handler.ServeHTTP(getResp, getReq)

				if getResp.Code != http.StatusNotFound {
					t.Errorf("database should be gone after deletion, but GET returned status %d", getResp.Code)
				}
			}
		})
	}

	t.Run("delete then put database of same name", func(t *testing.T) {
		rh := setUpRequestHandler()
		handler := New(rh)
		dbName := "db"
		dbPath := "/v1/" + dbName
		dbGetPath := dbPath + "/"

		doRequestAndAssertStatus := func(description, method, path string, expectedStatus int) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, path, nil)
			req = addAuth(req)
			resp := httptest.NewRecorder()

			handler.ServeHTTP(resp, req)
			if resp.Code != expectedStatus {
				t.Fatalf("%s: %s %s failed. Expected status %d, got %d", description, method, path, expectedStatus, resp.Code)
			}
			return resp
		}

		doRequestAndAssertStatus("database should be created", http.MethodPut, dbPath, http.StatusCreated)
		doRequestAndAssertStatus("database should exist before deletion", http.MethodGet, dbGetPath, http.StatusOK)

		doRequestAndAssertStatus("database delete should succeed", http.MethodDelete, dbPath, http.StatusNoContent)
		doRequestAndAssertStatus("database should be gone after deletion", http.MethodGet, dbGetPath, http.StatusNotFound)

		doRequestAndAssertStatus("new database should be created", http.MethodPut, dbPath, http.StatusCreated)
		doRequestAndAssertStatus("new database should exist", http.MethodGet, dbGetPath, http.StatusOK)
	})

	t.Run("delete non-empty database", func(t *testing.T) {
		rh := setUpRequestHandler()
		handler := New(rh)
		dbName := "db"
		dbPath := "/v1/" + dbName
		dbGetPath := dbPath + "/"
		docPath := dbPath + "/" + "doc1"

		doRequestAndAssertStatus := func(description, method, path string, expectedStatus int) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, path, nil)
			req = addAuth(req)
			resp := httptest.NewRecorder()

			handler.ServeHTTP(resp, req)
			if resp.Code != expectedStatus {
				t.Fatalf("%s: %s %s failed. Expected status %d, got %d", description, method, path, expectedStatus, resp.Code)
			}
			return resp
		}

		doRequestAndAssertStatus("database should be created", http.MethodPut, dbPath, http.StatusCreated)

		// put document
		putBody := strings.NewReader(`{"name": "test1"}`)
		putRequest := httptest.NewRequest(http.MethodPut, docPath, putBody)
		putRequest = addAuth(putRequest)
		putRequest.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(httptest.NewRecorder(), putRequest)

		doRequestAndAssertStatus("document should be accessible from GET document", http.MethodGet, docPath, http.StatusOK)

		doRequestAndAssertStatus("database delete should succeed", http.MethodDelete, dbPath, http.StatusNoContent)
		doRequestAndAssertStatus("database should be gone after deletion", http.MethodGet, dbGetPath, http.StatusNotFound)
		doRequestAndAssertStatus("document should be inaccessible from GET document after deletion", http.MethodGet, docPath, http.StatusNotFound)
	})
}
