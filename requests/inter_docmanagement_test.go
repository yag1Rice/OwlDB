package requests

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleGetDocument(t *testing.T) {
	tests := []struct {
		name         string
		dbName       string
		documentPath string
		setupData    bool
		wantStatus   int
		wantContains string
	}{
		{
			name:         "missing database name",
			dbName:       "",
			documentPath: "doc1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad path: // not allowed",
		},
		{
			name:         "missing document path",
			dbName:       "testdb",
			documentPath: "",
			wantStatus:   http.StatusNotFound,
			wantContains: "not found",
		},
		{
			name:         "database name contains slash",
			dbName:       "test%2Fdb", // test/db
			documentPath: "doc1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad resource path",
		},
		{
			name:         "nonexistent document",
			dbName:       "testdb",
			documentPath: "nonexistent",
			setupData:    false,
			wantStatus:   http.StatusNotFound,
			wantContains: "not found",
		},
		{
			name:         "existing document",
			dbName:       "testdb",
			documentPath: "doc1",
			setupData:    true,
			wantStatus:   http.StatusOK,
			wantContains: "",
		},
		{
			name:         "database name with space",
			dbName:       "test%20db", // test db
			documentPath: "doc1",
			setupData:    true,
			wantStatus:   http.StatusOK,
			wantContains: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rh := setUpRequestHandler()
			handler := New(rh)

			// Setup test data if needed
			if tt.setupData {
				putDbRequest := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName, nil)
				putDbRequest = addAuth(putDbRequest)
				handler.ServeHTTP(httptest.NewRecorder(), putDbRequest)

				putBody := strings.NewReader(`{"test": "data"}`)
				putDocRequest := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName+"/"+tt.documentPath, putBody)
				putDocRequest = addAuth(putDocRequest)
				putDocRequest.Header.Set("Content-Type", "application/json")
				handler.ServeHTTP(httptest.NewRecorder(), putDocRequest)
			}

			req := httptest.NewRequest(http.MethodGet, "/v1/"+tt.dbName+"/"+tt.documentPath, nil)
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
		})
	}
}

func TestHandlePutDocument(t *testing.T) {
	tests := []struct {
		name         string
		dbName       string
		documentPath string
		contentType  string
		requestBody  string
		username     string
		mode         string
		setupDB      bool
		rawURL       string
		wantStatus   int
		wantContains string
	}{
		{
			name:         "missing content type",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			wantStatus:   http.StatusBadRequest,
			wantContains: "content type must be application/json",
		},
		{
			name:         "wrong content type",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "text/plain",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			wantStatus:   http.StatusBadRequest,
			wantContains: "content type must be application/json",
		},
		{
			name:         "missing database name",
			dbName:       "",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad path: // not allowed",
		},
		{
			name:         "database name contains slash",
			dbName:       "test%2Fdb", // test/db
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			wantStatus:   http.StatusBadRequest,
			wantContains: "unable to create/replace document: bad resource path",
		},
		{
			name:         "missing document path",
			dbName:       "testdb",
			documentPath: "",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			wantStatus:   http.StatusNotFound,
			wantContains: "404 page not found",
		},
		{
			name:         "containing database does not exist",
			dbName:       "nonexistentdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			setupDB:      false,
			wantStatus:   http.StatusNotFound,
			wantContains: "containing collection/document does not exist",
		},
		{
			name:         "successful document creation",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			setupDB:      true,
			wantStatus:   http.StatusCreated,
			wantContains: "/v1/testdb/doc1",
		},
		{
			name:         "database name with space",
			dbName:       "test%20db", // test db
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			mode:         "",
			setupDB:      true,
			wantStatus:   http.StatusCreated,
			wantContains: stringifyJSON(uri{Uri: "/v1/test db/doc1"}),
		},
		{
			name:         "empty request body",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  "",
			username:     "user1",
			mode:         "",
			setupDB:      true,
			wantStatus:   http.StatusCreated,
			wantContains: "/v1/testdb/doc1",
		},
		{
			name:         "invalid json body",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"invalid": json}`,
			username:     "user1",
			mode:         "",
			setupDB:      true,
			wantStatus:   http.StatusCreated, // The handler doesn't validate JSON structure
			wantContains: "/v1/testdb/doc1",
		},
		{
			name:         "encoded slash between db and doc",
			dbName:       "p1group19db1",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"additionalProp1":"string"}`,
			username:     "user1",
			mode:         "",
			setupDB:      true,
			rawURL:       "/v1/p1group19db1%2Fdoc1",
			wantStatus:   http.StatusCreated,
			wantContains: stringifyJSON(uri{Uri: "/v1/p1group19db1/doc1"}),
		},
		{
			name:         "encoded slash then real slash causes double slash",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"x":1}`,
			username:     "user1",
			mode:         "",
			rawURL:       "/v1/testdb%2F/doc1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad path: // not allowed",
		},
		{
			name:         "real slash then encoded slash causes double slash",
			dbName:       "testdb",
			documentPath: "%2Fdoc1",
			contentType:  "application/json",
			requestBody:  `{"x":1}`,
			username:     "user1",
			mode:         "",
			rawURL:       "/v1/testdb/%2Fdoc1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad path: // not allowed",
		},
		{
			name:         "double-encoded slash in doc name does not split",
			dbName:       "testdb",
			documentPath: "%252Fdoc1",
			contentType:  "application/json",
			requestBody:  `{"x":1}`,
			username:     "user1",
			mode:         "",
			setupDB:      true,
			rawURL:       "/v1/testdb/%252Fdoc1",
			wantStatus:   http.StatusCreated,
			wantContains: stringifyJSON(uri{Uri: "/v1/testdb/%2Fdoc1"}),
		},
		{
			name:         "double-encoded slash in db name does not split",
			dbName:       "%252Fdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"x":1}`,
			username:     "user1",
			mode:         "",
			setupDB:      true,
			rawURL:       "/v1/%252Fdb/doc1",
			wantStatus:   http.StatusCreated,
			wantContains: stringifyJSON(uri{Uri: "/v1/%2Fdb/doc1"}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rh := setUpRequestHandler()
			handler := New(rh)

			// Setup database if needed
			if tt.setupDB {
				dbRequest := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName, nil)
				dbRequest = addAuth(dbRequest)
				handler.ServeHTTP(httptest.NewRecorder(), dbRequest)
			}

			url := "/v1/" + tt.dbName + "/" + tt.documentPath
			if tt.rawURL != "" {
				url = tt.rawURL
			}
			req := httptest.NewRequest(http.MethodPut, url, strings.NewReader(tt.requestBody))
			req = addAuth(req)
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}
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
		})
	}
}

func TestHandlePatchDocument(t *testing.T) {
	tests := []struct {
		name         string
		dbName       string
		documentPath string
		contentType  string
		requestBody  string
		username     string
		setupDB      bool
		rawURL       string
		wantStatus   int
		wantContains string
	}{
		{
			name:         "missing content type",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "content type must be application/json",
		},
		{
			name:         "wrong content type",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "text/plain",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "content type must be application/json",
		},
		{
			name:         "missing database name",
			dbName:       "",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "bad path: // not allowed",
		},
		{
			name:         "database name contains slash",
			dbName:       "test%2Fdb", // test/db
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			wantStatus:   http.StatusBadRequest,
			wantContains: "unable to create/replace document: bad resource path",
		},
		{
			name:         "missing document path",
			dbName:       "testdb",
			documentPath: "",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			wantStatus:   http.StatusNotFound,
			wantContains: "containing collection/document does not exist",
		},
		{
			name:         "containing database does not exist",
			dbName:       "nonexistentdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `{"test": "data"}`,
			username:     "user1",
			setupDB:      false,
			wantStatus:   http.StatusNotFound,
			wantContains: "containing collection/document does not exist",
		},
		{
			name:         "successful patch",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `[{"op": "ObjectAdd", "path": "/c", "value": []}]`,
			username:     "user1",
			setupDB:      true,
			wantStatus:   http.StatusOK,
			wantContains: `{"uri":"/v1/testdb/doc1","patchFailed":false,"message":"patch applied"}`,
		},
		{
			name:         "successful noop patch",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `[{"op": "ObjectAdd", "path": "/name", "value": null}]`,
			username:     "user1",
			setupDB:      true,
			wantStatus:   http.StatusOK,
			wantContains: `{"uri":"/v1/testdb/doc1","patchFailed":false,"message":"patch applied"}`,
		},
		{
			name:         "patchFailed",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `[{"op": "ArrayAdd", "path": "/name", "value": null}]`,
			username:     "user1",
			setupDB:      true,
			wantStatus:   http.StatusOK,
			wantContains: `"patchFailed":true`,
		},
		{
			name:         "empty request body",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  "",
			username:     "user1",
			setupDB:      true,
			wantStatus:   http.StatusBadRequest,
			wantContains: "unexpected end of JSON input",
		},
		{
			name:         "invalid patch request",
			dbName:       "testdb",
			documentPath: "doc1",
			contentType:  "application/json",
			requestBody:  `[{"op": "Whatever", "path": "/c", "value": []}]`,
			username:     "user1",
			setupDB:      true,
			wantStatus:   http.StatusBadRequest,
			wantContains: "unsupported op type for path parsing: Whatever",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rh := setUpRequestHandler()
			handler := New(rh)

			url := "/v1/" + tt.dbName + "/" + tt.documentPath
			if tt.rawURL != "" {
				url = tt.rawURL
			}

			// Setup database if needed
			if tt.setupDB {
				dbRequest := httptest.NewRequest(http.MethodPut, "/v1/"+tt.dbName, nil)
				dbRequest = addAuth(dbRequest)
				handler.ServeHTTP(httptest.NewRecorder(), dbRequest)

				docRequest := httptest.NewRequest(http.MethodPut, url, strings.NewReader(`{"name": "lloyd", "age": 100}`))
				docRequest = addAuth(docRequest)
				docRequest.Header.Set("Content-Type", "application/json")
				handler.ServeHTTP(httptest.NewRecorder(), docRequest)
			}

			req := httptest.NewRequest(http.MethodPatch, url, strings.NewReader(tt.requestBody))
			req = addAuth(req)
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}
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
		})
	}
}
