package requests

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOptions(t *testing.T) {
	// Instantiate RequestHandler to test its methods
	rh := &RequestHandler{}

	tests := []struct {
		name           string
		target         string
		handler        http.HandlerFunc
		allowedMethods string
		// Add custom headers to check for specific cases
		customHeaders map[string]string
	}{
		{
			name:           "Auth Path",
			target:         "/auth",
			handler:        handleOptionsAuth,
			allowedMethods: "POST, DELETE, OPTIONS",
		},
		{
			name:           "Database Path",
			target:         "/v1/{database}",
			handler:        handleOptionsDatabase,
			allowedMethods: "GET, POST, PUT, DELETE, OPTIONS",
		},
		{
			name:           "Database Path with Trailing Slash",
			target:         "/v1/{database}/",
			handler:        handleOptionsDatabase,
			allowedMethods: "GET, POST, PUT, DELETE, OPTIONS",
		},
		{
			name:           "Collection Path",
			target:         "/v1/{database}/{collectionPath}",
			handler:        handleOptionsCollectionPath,
			allowedMethods: "GET, POST, PUT, DELETE, OPTIONS",
		},
		{
			name:           "Document Path",
			target:         "/v1/{database}/{documentPath}",
			handler:        handleOptionsDocumentPath,
			allowedMethods: "GET, PATCH, PUT, DELETE, OPTIONS",
		},
		// New test for the /v1/ catch-all handler
		{
			name:           "All Options Handler for /v1/",
			target:         "/v1/",
			handler:        rh.allOptionsHandler,
			allowedMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		},
		// New test for the root catch-all handler
		{
			name:           "Basic Options Handler for Unknown Path",
			target:         "/some/unknown/path",
			handler:        rh.basicOptionsHandler,
			allowedMethods: "", // Expect empty Allow headers
			customHeaders: map[string]string{
				// We expect an empty string after the typo fix
				"Access-Control-Allow-Methods": "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testOptions(t, tt.target, tt.handler, tt.allowedMethods, tt.customHeaders)
		})
	}
}

func testOptions(t *testing.T, target string, handler http.HandlerFunc, allowedMethods string, customHeaders map[string]string) {
	request := httptest.NewRequest(http.MethodOptions, target, nil)
	w := httptest.NewRecorder()
	handler(w, request)

	resp := w.Result()
	defer func(body io.ReadCloser) {
		err := body.Close()
		if err != nil {
			t.Errorf("failed to close response body: %v", err)
		}
	}(resp.Body)

	// Default headers to check in all OPTIONS responses
	headersToCheck := map[string]string{
		"Access-Control-Allow-Origin":  "*",
		"Allow":                        allowedMethods,
		"Access-Control-Allow-Methods": allowedMethods,
		"Access-Control-Allow-Headers": "Content-Type, Authorization",
	}

	// Merge custom headers for specific test cases
	for key, value := range customHeaders {
		headersToCheck[key] = value
	}

	for key, expected := range headersToCheck {
		if got := resp.Header.Get(key); got != expected {
			t.Errorf("header %q = %q; expected %q", key, got, expected)
		}
	}

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %v; expected %v", resp.StatusCode, http.StatusOK)
	}
}
