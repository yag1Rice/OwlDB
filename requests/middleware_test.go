package requests

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestPathMiddleware_DoubleSlash tests the pathMiddleware to ensure it correctly handles paths with double slashes ("//").
func TestPathMiddleware_DoubleSlash(t *testing.T) {
	// A dummy handler that should NEVER be called by these tests.
	// If it is called, the test will fail, proving the middleware
	// did not correctly short-circuit the request.
	dummyNextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("middleware failed to stop request; next handler was called")
	})

	// Wrap the dummy handler with the middleware we want to test.
	testHandler := pathMiddleware(dummyNextHandler)

	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
		// A function to perform additional checks on the response
		verify func(t *testing.T, resp *http.Response)
	}{
		{
			name:           "OPTIONS request with double slash",
			method:         http.MethodOptions,
			path:           "/v1/data//base",
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, resp *http.Response) {
				// This case should trigger setBadDefaultOptions
				expectedMethods := "GET, POST, PUT, PATCH, DELETE, OPTIONS"
				if got := resp.Header.Get("Allow"); got != expectedMethods {
					t.Errorf("header 'Allow' = %q; expected %q", got, expectedMethods)
				}
				if got := resp.Header.Get("Access-Control-Allow-Methods"); got != expectedMethods {
					t.Errorf("header 'Access-Control-Allow-Methods' = %q; expected %q", got, expectedMethods)
				}
			},
		},
		{
			name:           "GET request with double slash",
			method:         http.MethodGet,
			path:           "/v1/data//base",
			expectedStatus: http.StatusBadRequest,
			verify: func(t *testing.T, resp *http.Response) {
				// This case should trigger the rejection for non-OPTIONS requests
				body, err := io.ReadAll(resp.Body)
				if err != nil {
					t.Fatalf("could not read response body: %v", err)
				}

				expectedMsg := "bad path: // not allowed"
				var gotMsg string
				// The response is JSON encoded ("..."), so we decode it.
				if err := json.Unmarshal(body, &gotMsg); err != nil {
					t.Fatalf("failed to unmarshal json body: %v", err)
				}

				if !strings.Contains(gotMsg, expectedMsg) {
					t.Errorf("response body = %q; expected to contain %q", gotMsg, expectedMsg)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			rr := httptest.NewRecorder()

			testHandler.ServeHTTP(rr, req)

			resp := rr.Result()
			// defer resp.Body.Close()
			defer func() {
				if err := resp.Body.Close(); err != nil {
					slog.Error("Error closing response body", "Error", err)
				}
			}()

			if resp.StatusCode != tc.expectedStatus {
				t.Errorf("status = %d; expected %d", resp.StatusCode, tc.expectedStatus)
			}

			// Run additional verification if provided
			if tc.verify != nil {
				tc.verify(t, resp)
			}
		})
	}
}
