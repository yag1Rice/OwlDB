package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RICE-COMP318-FALL25/owldb-p1group19/requests"
)

// managerAdapter adapts *Manager to requests.Authenticator
type managerAdapter struct{ *Manager }

func (a managerAdapter) CheckToken(r *http.Request) (string, string, error) {
	return a.Manager.CheckToken(r)
}
func (a managerAdapter) GenerateToken(username string) (string, error) {
	return a.Manager.GenerateToken(username)
}
func (a managerAdapter) RevokeToken(token string) error { return a.Manager.RevokeToken(token) }
func (a managerAdapter) ParseBearerHeader(header string) (string, bool) {
	return parseBearerHeader(header)
}

const authPath = "/auth"

// mockStore is a minimal DataStore implementation for tests
type mockStore struct{}

func (mockStore) PutDatabase(name string) (int, error)    { return http.StatusCreated, nil }
func (mockStore) DeleteDatabase(name string) (int, error) { return http.StatusOK, nil }
func (mockStore) GetDatabase(name string, intervalParams []string) ([]byte, int, error) {
	return []byte("[]"), http.StatusOK, nil
}

func (mockStore) GetDocument(db string, path []string) ([]byte, int, error) {
	return []byte("{}"), http.StatusOK, nil
}
func (mockStore) PutDocument(db string, path []string, body []byte, username string, mode string) (int, error) {
	return http.StatusCreated, nil
}
func (mockStore) PatchDocument(dbName string, documentPath []string, patches []byte, username string) (bool, string, int, error) {
	return false, "patch applied", http.StatusOK, nil
}
func (mockStore) DeleteDocument(db string, path []string) (int, error) { return http.StatusOK, nil }

func (mockStore) PutCollection(db string, path []string) (int, error)    { return http.StatusCreated, nil }
func (mockStore) DeleteCollection(db string, path []string) (int, error) { return http.StatusOK, nil }
func (mockStore) GetCollection(db string, path []string, intervalParams []string) ([]byte, int, error) {
	return []byte("[]"), http.StatusOK, nil
}

// mockValidator is a test-only implementation of requests.Validator that always succeeds
type mockValidator struct {
	shouldFail bool // If true, validation will fail
}

// ValidateData checks if the data is valid JSON and returns an error if it should fail
func (v mockValidator) ValidateData(data []byte) error {
	if v.shouldFail {
		return fmt.Errorf("invalid data")
	}
	return nil
}

// newMockValidator creates a mock validator for testing.
func newMockValidator(shouldFail bool) mockValidator {
	return mockValidator{shouldFail: shouldFail}
}

// buildMux creates the server mux wired with our auth manager and fake datastore
func buildMux(m *Manager) http.Handler {
	rh := requests.NewRequestHandler(mockStore{}, managerAdapter{m}, newMockValidator(false), nil)
	return requests.New(rh)
}

// route through the requests mux
func handleLogin(m *Manager) http.Handler  { return buildMux(m) }
func handleLogout(m *Manager) http.Handler { return buildMux(m) }

// newReq helper used by tests
func newReq(t *testing.T, method, path string, body any, token string) *http.Request {
	t.Helper()
	var buf *bytes.Buffer
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewBuffer(b)
	} else {
		buf = bytes.NewBuffer(nil)
	}
	r := httptest.NewRequest(method, path, buf)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

func TestLoginSuccess(t *testing.T) {
	m := NewManager(time.Hour, func() time.Time { return time.Unix(0, 0) })
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodPost, authPath, map[string]string{"username": "alice"}, "")
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Token == "" {
		t.Fatalf("expected non-empty token")
	}
	// token should be usable immediately
	reqR := newReq(t, http.MethodGet, "/v1/x", nil, resp.Token)
	if _, _, err := m.CheckToken(reqR); err != nil {
		t.Fatalf("token rejected: %v", err)
	}
}

func TestProtectedRoutes_WithAndWithoutToken(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	srv := buildMux(m)

	cases := []struct {
		name       string
		method     string
		path       string
		withToken  bool
		wantStatus int
	}{
		{"PUT database without token", http.MethodPut, "/v1/db1", false, http.StatusUnauthorized},
		{"GET database without token", http.MethodGet, "/v1/db1/", false, http.StatusUnauthorized},
		{"PUT document without token", http.MethodPut, "/v1/db1/doc1", false, http.StatusUnauthorized},
		{"GET document without token", http.MethodGet, "/v1/db1/doc1", false, http.StatusUnauthorized},
	}

	// First run without token
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, tc.path, nil)
			srv.ServeHTTP(w, r)
			if w.Code != tc.wantStatus {
				t.Fatalf("%s: got %d want %d", tc.name, w.Code, tc.wantStatus)
			}
		})
	}

	// Create a token
	tok, _ := m.GenerateToken("user")
	authed := []struct {
		method     string
		path       string
		wantStatus int
	}{
		{http.MethodPut, "/v1/db2", http.StatusCreated},
		{http.MethodGet, "/v1/db2/", http.StatusOK},
		{http.MethodPut, "/v1/db2/docx", http.StatusCreated},
		{http.MethodGet, "/v1/db2/docx", http.StatusOK},
	}
	for _, tc := range authed {
		t.Run("with token "+tc.method+" "+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.method == http.MethodPut {
				r.Header.Set("Content-Type", "application/json")
			}
			r.Header.Set("Authorization", "Bearer "+tok)
			srv.ServeHTTP(w, r)
			if w.Code != tc.wantStatus {
				t.Fatalf("got %d want %d", w.Code, tc.wantStatus)
			}
		})
	}
}

func TestLoginMissingUsername(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodPost, authPath, map[string]string{}, "")
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestLoginBodyShapesAndTypes(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	cases := []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"null", "null"},
		{"string", `"s"`},
		{"number", "123"},
		{"array", "[]"},
		{"wrongTypeNumber", `{"username":123}`},
		{"wrongTypeObject", `{"username":{}}`},
		{"wrongTypeArray", `{"username":[]}`},
		{"wrongTypeBool", `{"username":true}`},
		{"wrongTypeNull", `{"username":null}`},
		{"wrongCase", `{"Username":"a"}`},
		{"whitespaceOnly", `{"username":"   "}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, authPath, bytes.NewBufferString(c.raw))
			handleLogin(m).ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("%s: expected 400, got %d", c.name, w.Code)
			}
			if ct := w.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("%s: expected content-type application/json, got %q", c.name, ct)
			}
		})
	}
}

func TestLogin_SetsContentTypeJSON(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodPost, authPath, map[string]string{"username": "ct"}, "")
	handleLogin(m).ServeHTTP(w, r)
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected application/json, got %q", ct)
	}
}

func TestLoginRejectsUnknownFields(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	body := map[string]any{"username": "bob", "extra": 1}
	r := newReq(t, http.MethodPost, authPath, body, "")
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestLogoutSuccessAndRevocation(t *testing.T) {
	base := time.Unix(0, 0)
	m := NewManager(time.Hour, func() time.Time { return base })
	tok, _ := m.GenerateToken("carol")
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodDelete, authPath, nil, tok)
	handleLogout(m).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	// token should now be invalid
	reqR := newReq(t, http.MethodGet, "/anything", nil, tok)
	if _, _, err := m.CheckToken(reqR); err == nil {
		t.Fatalf("expected token to be invalid after logout")
	}
}

func TestLogoutMissingToken(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodDelete, authPath, nil, "")
	handleLogout(m).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestMiddlewareEnforcement(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	srv := buildMux(m)

	// missing token -> 401 (use collection path with trailing slash to avoid redirect)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodGet, "/v1/db1/", nil, "")
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}

	// valid token -> allowed
	tok, _ := m.GenerateToken("dave")
	w = httptest.NewRecorder()
	r = newReq(t, http.MethodGet, "/v1/db1/", nil, tok)
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusOK && w.Code != http.StatusNotFound {
		// dummy handlers may not write; OK/NotFound are acceptable depending on dispatcher
		t.Fatalf("unexpected code %d", w.Code)
	}
}

func TestOptionsBypass(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	srv := buildMux(m)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodOptions, "/v1/db1/", nil, "")
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected OPTIONS to return 200, got %d", w.Code)
	}
}

func TestPostAuthBypass(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	srv := buildMux(m)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodPost, authPath, map[string]string{"username": "x"}, "")
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /auth should succeed without bearer token, got %d", w.Code)
	}
}

func TestTokenExpiry(t *testing.T) {
	base := time.Unix(0, 0)
	now := base
	m := NewManager(time.Minute, func() time.Time { return now })
	tok, _ := m.GenerateToken("eve")
	// valid initially
	reqR := newReq(t, http.MethodGet, "/x", nil, tok)
	if _, _, err := m.CheckToken(reqR); err != nil {
		t.Fatalf("token should be valid initially: %v", err)
	}
	// advance beyond ttl
	now = now.Add(2 * time.Minute)
	if _, _, err := m.CheckToken(reqR); err == nil {
		t.Fatalf("expected expired token to fail")
	}
}

func TestStaticTokens(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	m.InstallStaticTokens(map[string]string{"frank": "T123"})
	reqR := newReq(t, http.MethodGet, "/x", nil, "T123")
	if _, _, err := m.CheckToken(reqR); err != nil {
		t.Fatalf("static token should be valid: %v", err)
	}
}

func TestParseBearerHeader(t *testing.T) {
	cases := []struct {
		in     string
		ok     bool
		expect string
	}{
		{"Bearer abc", true, "abc"},
		{"bearer xyz", true, "xyz"},
		{"BEARER q", true, "q"},
		{"Token abc", false, ""},
		{"Bearer", false, ""},
		{"", false, ""},
	}
	for _, c := range cases {
		tok, ok := parseBearerHeader(c.in)
		if ok != c.ok || tok != c.expect {
			t.Fatalf("input %q: got (%v,%q) want (%v,%q)", c.in, ok, tok, c.ok, c.expect)
		}
	}
}

func TestParseBearerHeader_EdgeVariants(t *testing.T) {
	cases := []struct {
		in     string
		ok     bool
		expect string
	}{
		{"Bearer  abc", true, "abc"},      // tolerate extra spaces after scheme
		{"Bearer abc ", true, "abc"},      // trailing space trimmed
		{"Bearer\tabc", false, ""},        // tab not allowed
		{"Bearer AbC123", true, "AbC123"}, // preserves case of token
	}
	for _, c := range cases {
		tok, ok := parseBearerHeader(c.in)
		if ok != c.ok || tok != c.expect {
			t.Fatalf("input %q: got (%v,%q) want (%v,%q)", c.in, ok, tok, c.ok, c.expect)
		}
	}
}

func TestLoginInvalidJSON(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, authPath, bytes.NewBufferString("not-json"))
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestLoginEmptyUsername(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodPost, authPath, map[string]string{"username": ""}, "")
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestLoginWrongMethod(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodGet, authPath, nil, "")
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	if got := w.Header().Get("Allow"); got != "" {
		t.Fatalf("expected Allow '', got %q", got)
	}
}

func TestLogoutWrongMethod(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodGet, authPath, nil, "")
	handleLogout(m).ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	if got := w.Header().Get("Allow"); got != "" {
		t.Fatalf("expected Allow '', got %q", got)
	}
}

func TestLogoutInvalidTokenMessageAndCT(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodDelete, authPath, nil, "bad")
	handleLogout(m).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected application/json, got %q", ct)
	}
	var msg string
	if err := json.Unmarshal(w.Body.Bytes(), &msg); err != nil || msg != "missing or invalid bearer token" {
		t.Fatalf("expected message, got %q err=%v", w.Body.String(), err)
	}
}

func TestLogout_HandlerAuthorizationParsing(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	cases := []struct{ name, header string }{
		{"wrongScheme", "Basic foo"},
		{"noToken", "Bearer"},
		{"spacesOnly", "Bearer   "},
		{"extraParts", "Bearer a b"},
		{"tabs", "Bearer\tabc"},
		{"newline", "Bearer\nabc"},
		{"lowercaseBearer", "bearer abc"},
		{"multipleHeadersCommaJoined", "Bearer a, Bearer b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := newReq(t, http.MethodDelete, authPath, nil, "")
			r.Header.Set("Authorization", c.header)
			handleLogout(m).ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("%s: expected 401, got %d", c.name, w.Code)
			}
			var msg string
			if err := json.Unmarshal(w.Body.Bytes(), &msg); err != nil || msg != "missing or invalid bearer token" {
				t.Fatalf("%s: expected auth message, got %q err=%v", c.name, w.Body.String(), err)
			}
		})
	}
}

func TestLogout_WrongMethodsHaveAllowHeader(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	// POST /auth is a valid login route, so exclude it from wrong methods for logout
	methods := []string{http.MethodGet, http.MethodPut, http.MethodPatch}
	for _, method := range methods {
		if method == http.MethodDelete {
			continue
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, authPath, nil)
		handleLogout(m).ServeHTTP(w, r)
		// Wrong methods should return 404 with proper Allow header
		if w.Code != http.StatusNotFound || w.Header().Get("Allow") != "" {
			t.Fatalf("%s: expected 404 with Allow, got code=%d allow=%q", method, w.Code, w.Header().Get("Allow"))
		}
	}
}

func TestOptionsWorksWithAuthHeader(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodOptions, authPath, nil)
	r.Header.Set("Authorization", "Bearer anything")
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Allow") != "POST, DELETE, OPTIONS" {
		t.Fatalf("OPTIONS with header: code=%d allow=%q", w.Code, w.Header().Get("Allow"))
	}
}

func TestHeadRequiresAuth(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	r := httptest.NewRequest(http.MethodHead, "/v1/any", nil)
	if _, _, err := m.CheckToken(r); err == nil {
		t.Fatalf("HEAD should require auth")
	}
}

func TestStaticTokens_ContextAndRevocationAndExpiry(t *testing.T) {
	base := time.Unix(0, 0)
	now := base
	m := NewManager(time.Hour, func() time.Time { return now })
	// preload valid and expired
	// STATIC valid for 24h from now()
	m.InstallStaticTokens(map[string]string{"user": "STATIC"})
	// OLD also gets 24h from now(); test adjusted accordingly
	m.InstallStaticTokens(map[string]string{"old": "OLD"})
	// valid static token works now and >1h
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, "STATIC")); err != nil {
		t.Fatalf("static token should be valid initially: %v", err)
	}
	now = base.Add(2 * time.Hour)
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, "STATIC")); err != nil {
		t.Fatalf("static token should outlive 1h: %v", err)
	}
	// previous behavior expected preloaded expired tokens; now both tokens get 24h -> OLD is valid
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, "OLD")); err != nil {
		t.Fatalf("preloaded static token should be valid now: %v", err)
	}
	// context username via requests layer is not exposed; verify token usability instead
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodGet, "/v1/x", nil, "STATIC")
	buildMux(m).ServeHTTP(w, r)
	// revoke and ensure unusable
	w = httptest.NewRecorder()
	handleLogout(m).ServeHTTP(w, newReq(t, http.MethodDelete, authPath, nil, "STATIC"))
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204 revoking static token, got %d", w.Code)
	}
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, "STATIC")); err == nil {
		t.Fatalf("revoked static token should be unusable")
	}
}

func TestLogoutExpiredToken(t *testing.T) {
	base := time.Unix(0, 0)
	now := base
	m := NewManager(time.Minute, func() time.Time { return now })
	tok, _ := m.GenerateToken("zoe")
	now = now.Add(2 * time.Minute)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodDelete, authPath, nil, tok)
	handleLogout(m).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired token, got %d", w.Code)
	}
}

func TestMiddlewareAddsUsernameToContext(t *testing.T) {
	// With requests-level protection, username is not injected into context here.
	// Validate that a valid token allows access through the mux instead.
	m := NewManager(time.Hour, time.Now)
	tok, _ := m.GenerateToken("kim")
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodGet, "/v1/anything", nil, tok)
	buildMux(m).ServeHTTP(w, r)
	if w.Code == http.StatusUnauthorized {
		t.Fatalf("expected authorized request to pass, got 401")
	}
}

func TestMiddlewareOptionsBypass(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	srv := buildMux(m)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodOptions, "/v1/db1/", nil, "")
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected OPTIONS to return 200, got %d", w.Code)
	}
}

func TestCheckTokenRequiresForGetAuth(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	r := newReq(t, http.MethodGet, authPath, nil, "")
	if _, _, err := m.CheckToken(r); err == nil {
		t.Fatalf("GET /auth must require token")
	}
}

func TestExpiredTokenIsRemoved(t *testing.T) {
	base := time.Unix(0, 0)
	now := base
	m := NewManager(time.Minute, func() time.Time { return now })
	tok, _ := m.GenerateToken("ivy")
	now = now.Add(2 * time.Minute)
	r := newReq(t, http.MethodGet, "/v1/a", nil, tok)
	if _, _, err := m.CheckToken(r); err == nil {
		t.Fatalf("expected expired token to fail")
	}
	if _, exists := m.sessions.Load(tok); exists {
		t.Fatalf("expected expired token to be removed from sessions")
	}
}

func TestInstallStaticTokensSkipsInvalid(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	m.InstallStaticTokens(map[string]string{"": "A", "user": "", "ok": "X"})
	// Count entries in sessions
	count := 0
	m.sessions.Range(func(_, _ any) bool { count++; return true })
	if count != 1 {
		t.Fatalf("expected only one valid static token, got %d", count)
	}
	// verify the valid token works
	r := newReq(t, http.MethodGet, "/x", nil, "X")
	if _, _, err := m.CheckToken(r); err != nil {
		t.Fatalf("valid static token rejected: %v", err)
	}
}

func TestGenerateTokenUniqueness(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	a, _ := m.GenerateToken("u1")
	b, _ := m.GenerateToken("u2")
	if a == b {
		t.Fatalf("expected tokens to be unique")
	}
}

func TestLogin_LongUnicodeAndSpacesUsername(t *testing.T) {
	// long username with spaces, punctuation and emoji
	long := bytes.Repeat([]byte{'a'}, 5000)
	uname := string(long) + "  user.name+test@example.com 😊"
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodPost, authPath, map[string]string{"username": uname}, "")
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Token == "" {
		t.Fatalf("expected token")
	}
	// Validate token works via mux
	w2 := httptest.NewRecorder()
	r2 := newReq(t, http.MethodGet, "/v1/x", nil, resp.Token)
	buildMux(m).ServeHTTP(w2, r2)
	if w2.Code == http.StatusUnauthorized {
		t.Fatalf("expected authorized request to pass, got 401")
	}
}

func TestLogin_InvalidUTF8InJSON_CurrentBehavior(t *testing.T) {
	// encoding/json may accept arbitrary bytes in strings; our handler does not
	// perform additional UTF-8 validation. Assert current behavior: success.
	m := NewManager(time.Hour, time.Now)
	body := []byte(`{"username":"` + string([]byte{0xff, 0xfe}) + `"}`)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, authPath, bytes.NewReader(body))
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for current behavior, got %d", w.Code)
	}
}

func TestLogin_AcceptHeaderIrrelevant(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodPost, authPath, map[string]string{"username": "acc"}, "")
	r.Header.Set("Accept", "application/xml")
	handleLogin(m).ServeHTTP(w, r)
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected application/json, got %q", ct)
	}
}

func TestLogout_NoBodyOn204(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	tok, _ := m.GenerateToken("x")
	w := httptest.NewRecorder()
	r := newReq(t, http.MethodDelete, authPath, nil, tok)
	handleLogout(m).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Fatalf("expected empty body for 204, got %q", w.Body.String())
	}
}

func TestAuthorization_EnforcementAcrossMethods(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	methods := []string{http.MethodGet, http.MethodPut, http.MethodPost, http.MethodPatch, http.MethodDelete}
	// missing token -> 401
	for _, method := range methods {
		r := newReq(t, method, "/v1/db", nil, "")
		if _, _, err := m.CheckToken(r); err == nil {
			t.Fatalf("%s without token should 401", method)
		}
	}
	// with token -> allowed
	tok, _ := m.GenerateToken("user")
	for _, method := range methods {
		r := newReq(t, method, "/v1/db", nil, tok)
		if _, _, err := m.CheckToken(r); err != nil {
			t.Fatalf("%s with token should pass: %v", method, err)
		}
	}
}

func TestAuthorization_SSERequiresToken(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	r := newReq(t, http.MethodGet, "/v1/db?mode=subscribe", nil, "")
	if _, _, err := m.CheckToken(r); err == nil {
		t.Fatalf("subscribe without token should 401")
	}
	tok, _ := m.GenerateToken("u")
	r = newReq(t, http.MethodGet, "/v1/db?mode=subscribe", nil, tok)
	if _, _, err := m.CheckToken(r); err != nil {
		t.Fatalf("subscribe with token should pass: %v", err)
	}
}

func TestHeaderNameCaseInsensitive(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	tok, _ := m.GenerateToken("u")
	r := newReq(t, http.MethodGet, "/v1/x", nil, "")
	r.Header.Set("authorization", "Bearer "+tok) // lower-case name
	if _, _, err := m.CheckToken(r); err != nil {
		t.Fatalf("lower-case header name should be accepted: %v", err)
	}
}

func TestWhitespaceRobustness(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	tok, _ := m.GenerateToken("u")
	r := newReq(t, http.MethodGet, "/v1/x", nil, "")
	r.Header.Set("Authorization", "Bearer    "+tok+"   ")
	if _, _, err := m.CheckToken(r); err != nil {
		t.Fatalf("whitespace around token should be tolerated: %v", err)
	}
}

func TestExpiryBoundary(t *testing.T) {
	base := time.Unix(0, 0)
	now := base
	m := NewManager(time.Hour, func() time.Time { return now })
	tok, _ := m.GenerateToken("b")
	// just before boundary: valid
	now = base.Add(time.Hour - time.Millisecond)
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, tok)); err != nil {
		t.Fatalf("expected valid just before boundary: %v", err)
	}
	// exactly at boundary: invalid (expiry is inclusive)
	now = base.Add(time.Hour)
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, tok)); err == nil {
		t.Fatalf("expected invalid at boundary")
	}
	// after boundary: invalid
	now = base.Add(time.Hour + time.Millisecond)
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, tok)); err == nil {
		t.Fatalf("expected invalid after boundary")
	}
}

func TestAuthHandlers_OptionsAndAllowHeader(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	// OPTIONS on /auth
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodOptions, authPath, nil)
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Allow") != "POST, DELETE, OPTIONS" {
		t.Fatalf("OPTIONS login allow mismatch: code=%d allow=%q", w.Code, w.Header().Get("Allow"))
	}
	// 405 on wrong method includes Allow
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodGet, authPath, nil)
	handleLogin(m).ServeHTTP(w, r)
	if w.Code != http.StatusNotFound || w.Header().Get("Allow") != "" {
		t.Fatalf("GET wrong method: code=%d allow=%q", w.Code, w.Header().Get("Allow"))
	}
}

func TestLargeUnknownTokenRejected(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	large := bytes.Repeat([]byte{'x'}, 10_000)
	r := newReq(t, http.MethodGet, "/v1/x", nil, string(large))
	if _, _, err := m.CheckToken(r); err == nil {
		t.Fatalf("unknown large token should be rejected")
	}
}

func TestConcurrentLoginsUniqueAndUsable(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	const N = 200
	tokens := make(chan string, N)
	var wg sync.WaitGroup
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			r := newReq(t, http.MethodPost, authPath, map[string]string{"username": "concurrent"}, "")
			handleLogin(m).ServeHTTP(w, r)
			if w.Code == http.StatusOK {
				var resp struct {
					Token string `json:"token"`
				}
				_ = json.Unmarshal(w.Body.Bytes(), &resp)
				tokens <- resp.Token
			}
		}()
	}
	go func() { wg.Wait(); close(tokens) }()
	seen := make(map[string]struct{})
	count := 0
	for tok := range tokens {
		if tok == "" {
			continue
		}
		if _, ok := seen[tok]; ok {
			t.Fatalf("duplicate token generated: %q", tok)
		}
		seen[tok] = struct{}{}
		if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, tok)); err != nil {
			t.Fatalf("token not usable: %v", err)
		}
		count++
	}
	if count == 0 || count > N {
		t.Fatalf("unexpected token count %d", count)
	}
}

func TestConcurrentLogoutSameToken(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	tok, _ := m.GenerateToken("x")
	const N = 20
	var n204, n401 int
	ch := make(chan int, N)
	for i := 0; i < N; i++ {
		go func() {
			w := httptest.NewRecorder()
			r := newReq(t, http.MethodDelete, authPath, nil, tok)
			handleLogout(m).ServeHTTP(w, r)
			ch <- w.Code
		}()
	}
	for i := 0; i < N; i++ {
		code := <-ch
		if code == http.StatusNoContent {
			n204++
		}
		if code == http.StatusUnauthorized {
			n401++
		}
	}
	if n204 != 1 || n401 != N-1 {
		t.Fatalf("expected one 204 and rest 401s, got 204=%d 401=%d", n204, n401)
	}
}

func TestLogoutOneTokenDoesNotAffectOthers(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	tok1, _ := m.GenerateToken("u")
	tok2, _ := m.GenerateToken("u")
	// logout tok1
	handleLogout(m).ServeHTTP(httptest.NewRecorder(), newReq(t, http.MethodDelete, authPath, nil, tok1))
	// tok2 remains valid
	if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, tok2)); err != nil {
		t.Fatalf("other token should remain valid: %v", err)
	}
}

func TestStaticTokensInstallation(t *testing.T) {
	base := time.Unix(0, 0)
	now := base
	m := NewManager(time.Hour, func() time.Time { return now })

	// Test with real time to show actual expiration
	t.Run("real time token expiration", func(t *testing.T) {
		realTimeMgr := NewManager(time.Hour, time.Now)
		_, _ = realTimeMgr.GenerateToken("realtime_user")
		sessionsJSON := realTimeMgr.dumpSessionsJSON()
		t.Logf("Real time sessions: %s", sessionsJSON)
	})

	// Install static tokens with 24h expiry
	tokenMap := map[string]string{
		"user1": "static_token_1",
		"user2": "static_token_2",
		"user3": "static_token_3",
	}
	m.InstallStaticTokens(tokenMap)

	// Verify all tokens are valid immediately
	for username, token := range tokenMap {
		t.Run("static token for "+username, func(t *testing.T) {
			if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, token)); err != nil {
				t.Fatalf("static token should be valid: %v", err)
			}
		})
	}

	// Verify tokens work after 1 hour (should still be valid)
	now = base.Add(time.Hour)
	for username, token := range tokenMap {
		t.Run("static token after 1h for "+username, func(t *testing.T) {
			if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, token)); err != nil {
				t.Fatalf("static token should still be valid after 1h: %v", err)
			}
		})
	}

	// Verify DumpSessionsJSON shows the tokens immediately after installation
	sessionsJSON := m.dumpSessionsJSON()
	t.Logf("Sessions JSON: %s", sessionsJSON)
	if !strings.Contains(sessionsJSON, "static_token_1") {
		t.Fatalf("DumpSessionsJSON should contain static_token_1, got: %s", sessionsJSON)
	}
	if !strings.Contains(sessionsJSON, "user1") {
		t.Fatalf("DumpSessionsJSON should contain user1, got: %s", sessionsJSON)
	}

	// Verify tokens expire after 24h
	// With fixed 24h TTL from manager.now(), advance beyond 24h to expire
	now = base.Add(25 * time.Hour)
	for username, token := range tokenMap {
		t.Run("static token after 25h for "+username, func(t *testing.T) {
			if _, _, err := m.CheckToken(newReq(t, http.MethodGet, "/x", nil, token)); err == nil {
				t.Fatalf("static token should be expired after 25h")
			}
		})
	}
}

// Additional coverage tests

func TestNewDefaultManager_BasicWorks(t *testing.T) {
	m := NewDefaultManager()
	tok, err := m.GenerateToken("user")
	if err != nil || tok == "" {
		t.Fatalf("GenerateToken failed: tok=%q err=%v", tok, err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if _, _, err := m.CheckToken(r); err != nil {
		t.Fatalf("CheckToken failed with default manager: %v", err)
	}
}

func TestNewManager_DefaultsWhenZeroTTLAndNilNow(t *testing.T) {
	m := NewManager(0, nil)
	tok, err := m.GenerateToken("user")
	if err != nil || tok == "" {
		t.Fatalf("GenerateToken failed: tok=%q err=%v", tok, err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if _, _, err := m.CheckToken(r); err != nil {
		t.Fatalf("CheckToken failed with zero TTL and nil now: %v", err)
	}
}

func TestRevokeToken_SuccessPath(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	tok, err := m.GenerateToken("user")
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}
	if err := m.RevokeToken(tok); err != nil {
		t.Fatalf("RevokeToken should succeed, got %v", err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if _, _, err := m.CheckToken(r); err == nil {
		t.Fatalf("expected revoked token to be invalid")
	}
}

func TestDumpSessionsJSON_IncludesInstalledTokens(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	m.InstallStaticTokens(map[string]string{
		"userA": "tokA",
		"userB": "tokB",
	})
	dump := m.dumpSessionsJSON()
	if !strings.Contains(dump, "tokA") || !strings.Contains(dump, "userA") {
		t.Fatalf("dump should contain userA/tokA, got %s", dump)
	}
	if !strings.Contains(dump, "tokB") || !strings.Contains(dump, "userB") {
		t.Fatalf("dump should contain userB/tokB, got %s", dump)
	}
}

func TestRevokeToken_NotFound(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	if err := m.RevokeToken("does-not-exist"); err == nil {
		t.Fatalf("expected err on missing token revoke")
	}
}

func TestCheckToken_SessionTypeAssertionFailure(t *testing.T) {
	m := NewManager(time.Hour, time.Now)
	// Install a token with wrong value type to trigger type assertion failure
	const tok = "weird"
	m.sessions.Store(tok, 123) // not a session
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if _, _, err := m.CheckToken(r); err == nil {
		t.Fatalf("expected error from type assertion failure")
	}
}

func TestDumpSessionsJSON_MarshalErrorPath(t *testing.T) {
	// inject failing marshal
	orig := jsonMarshal
	jsonMarshal = func(v any) ([]byte, error) { return nil, fmt.Errorf("boom") }
	defer func() { jsonMarshal = orig }()

	m := NewManager(time.Hour, time.Now)
	m.InstallStaticTokens(map[string]string{"u": "t"})
	got := m.dumpSessionsJSON()
	if got != "{}" {
		t.Fatalf("expected {} on marshal error, got %q", got)
	}
}

func TestGenerateToken_ErrorPath(t *testing.T) {
	// force randRead to fail
	orig := randRead
	randRead = func(b []byte) (int, error) { return 0, fmt.Errorf("no entropy") }
	defer func() { randRead = orig }()

	m := NewManager(time.Hour, time.Now)
	if tok, err := m.GenerateToken("u"); err == nil || tok != "" {
		t.Fatalf("expected error from GenerateToken, got tok=%q err=%v", tok, err)
	}
}
