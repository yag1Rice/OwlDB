package requests

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RICE-COMP318-FALL25/owldb-p1group19/auth"
)

// fakeAuth is a lightweight test double for Authenticator
type fakeAuth struct {
	checkToken    func(r *http.Request) (string, string, error)
	generateToken func(username string) (string, error)
	revokeToken   func(token string) error
}

func (f fakeAuth) CheckToken(r *http.Request) (string, string, error) {
	if f.checkToken != nil {
		return f.checkToken(r)
	}
	return "", "", errors.New("not implemented")
}

func (f fakeAuth) GenerateToken(username string) (string, error) {
	if f.generateToken != nil {
		return f.generateToken(username)
	}
	return "", errors.New("not implemented")
}

func (f fakeAuth) RevokeToken(token string) error {
	if f.revokeToken != nil {
		return f.revokeToken(token)
	}
	return errors.New("not implemented")
}

// errWriter wraps a ResponseRecorder but makes Write return an error
type errWriter struct{ *httptest.ResponseRecorder }

func (w errWriter) Write(b []byte) (int, error) { return 0, errors.New("forced write error") }

func TestHandleLogin_Success(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) {
		return "tok123", nil
	}}}

	req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"username":"alice"}`))
	w := httptest.NewRecorder()
	rh.handleLogin(w, req)

	resp := w.Result()
	defer func(body io.ReadCloser) { _ = body.Close() }(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %v; want %v", resp.StatusCode, http.StatusOK)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q; want application/json", ct)
	}
	var out tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out.Token != "tok123" {
		t.Fatalf("token = %q; want tok123", out.Token)
	}
}

func TestHandleLogin_WhitespaceUsername_BadRequest(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) {
		return "tok", nil
	}}}
	req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"username":"  \t"}`))
	w := httptest.NewRecorder()
	rh.handleLogin(w, req)
	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %v; want %v", w.Result().StatusCode, http.StatusBadRequest)
	}
}

func TestHandleLogin_MissingOrInvalidBody_BadRequest(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) {
		return "tok", nil
	}}}
	// empty body triggers bad request
	req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(""))
	w := httptest.NewRecorder()
	rh.handleLogin(w, req)
	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %v; want %v", w.Result().StatusCode, http.StatusBadRequest)
	}
	// additional properties also trigger bad request
	req2 := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"username":"a", "extra":1}`))
	w2 := httptest.NewRecorder()
	rh.handleLogin(w2, req2)
	if w2.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %v; want %v", w2.Result().StatusCode, http.StatusBadRequest)
	}
}

func TestHandleLogin_InvalidUsernameType_BadRequest(t *testing.T) {
	// username is not a string
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) {
		return "tok", nil
	}}}
	req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"username":123}`))
	w := httptest.NewRecorder()
	rh.handleLogin(w, req)
	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %v; want %v", w.Result().StatusCode, http.StatusBadRequest)
	}
}

func TestHandleLogin_GenerateTokenError_500(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) {
		return "", errors.New("gen failed")
	}}}
	req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"username":"alice"}`))
	w := httptest.NewRecorder()
	rh.handleLogin(w, req)
	if w.Result().StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %v; want %v", w.Result().StatusCode, http.StatusInternalServerError)
	}
}

func TestHandleLogout_Unauthorized_NoHeader(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{checkToken: func(r *http.Request) (string, string, error) {
		return "", "", errors.New("bad token")
	}}}
	req := httptest.NewRequest(http.MethodDelete, "/auth", nil)
	w := httptest.NewRecorder()
	rh.handleLogout(w, req)
	resp := w.Result()
	defer func(body io.ReadCloser) { _ = body.Close() }(resp.Body)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %v; want %v", resp.StatusCode, http.StatusUnauthorized)
	}
}

func TestHandleLogout_Success_ValidToken(t *testing.T) {
	// use real manager to validate integration flow
	mgr := auth.NewDefaultManager()
	tok, err := mgr.GenerateToken("tester")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	rh := RequestHandler{auth: mgr}
	req := httptest.NewRequest(http.MethodDelete, "/auth", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	rh.handleLogout(w, req)
	if w.Result().StatusCode != http.StatusNoContent {
		t.Fatalf("status = %v; want %v", w.Result().StatusCode, http.StatusNoContent)
	}
}

func TestHandleLogout_RevokeError_401(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{
		checkToken:  func(r *http.Request) (string, string, error) { return "abc", "user", nil },
		revokeToken: func(token string) error { return errors.New("cannot revoke") },
	}}
	req := httptest.NewRequest(http.MethodDelete, "/auth", nil)
	w := httptest.NewRecorder()
	rh.handleLogout(w, req)
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %v; want %v", w.Result().StatusCode, http.StatusUnauthorized)
	}
}

func TestCheckAuth_Success(t *testing.T) {
	f := fakeAuth{checkToken: func(r *http.Request) (string, string, error) { return "tok", "bob", nil }}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	user, ok := checkAuth(f, w, req)
	if !ok || user != "bob" {
		t.Fatalf("checkAuth = (%v,%v); want (bob,true)", user, ok)
	}
}

func TestCheckAuth_Failure_Writes401(t *testing.T) {
	f := fakeAuth{checkToken: func(r *http.Request) (string, string, error) { return "", "", errors.New("bad") }}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	_, ok := checkAuth(f, w, req)
	resp := w.Result()
	defer func(body io.ReadCloser) { _ = body.Close() }(resp.Body)
	if ok {
		t.Fatalf("checkAuth ok=true; want false")
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %v; want %v", resp.StatusCode, http.StatusUnauthorized)
	}
}

// Write-error behavior tests for auth

// Test handleLogin branches where writing the JSON body fails; should not panic
func TestHandleLogin_WriteErrors_NoPanic(t *testing.T) {
	// happy path token generator (won't be reached for bad requests)
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) { return "tok", nil }}}

	cases := []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"additional property", `{"username":"a","extra":1}`},
		{"invalid username type", `{"username":123}`},
		{"whitespace username", `{"username":"  \t"}`},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(c.body))
			rec := httptest.NewRecorder()
			w := errWriter{rec}
			rh.handleLogin(w, req)
			// First WriteHeader(400) remains even if body write fails
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %v; want %v", rec.Code, http.StatusBadRequest)
			}
		})
	}
}

// Exercise token marshal/write error branches
func TestHandleLogin_TokenMarshalAndWriteErrors(t *testing.T) {
	// Force GenerateToken to succeed so handler proceeds to write response
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) { return "tok", nil }}}

	req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"username":"bob"}`))
	rec := httptest.NewRecorder()
	w := errWriter{rec}
	rh.handleLogin(w, req)
	// Handler attempts to write token JSON; our writer forces 500 after write error
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %v; want %v", rec.Code, http.StatusInternalServerError)
	}
}

// Cover checkAuth write error branch; ensure no panic on write error
func TestCheckAuth_WriteError_NoPanic_Again(t *testing.T) {
	f := fakeAuth{checkToken: func(r *http.Request) (string, string, error) { return "", "", errors.New("bad") }}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	w := errWriter{rec}
	_, ok := checkAuth(f, w, req)
	if ok {
		t.Fatalf("checkAuth ok=true; want false")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %v; want %v", rec.Code, http.StatusUnauthorized)
	}
}

func TestCheckAuth_WriteErrorDoesNotPanic(t *testing.T) {
	// Force unauthorized path then make body write fail
	f := fakeAuth{checkToken: func(r *http.Request) (string, string, error) { return "", "", errors.New("bad") }}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	w := errWriter{rec}
	_, ok := checkAuth(f, w, req)
	if ok {
		t.Fatalf("checkAuth ok=true; want false")
	}
	// First WriteHeader(401) remains in effect even if write error occurs
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %v; want %v", rec.Code, http.StatusUnauthorized)
	}
}

func TestHandleLogin_WriteErrorTriggers500(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{generateToken: func(username string) (string, error) { return "tok", nil }}}
	req := httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"username":"bob"}`))
	rec := httptest.NewRecorder()
	w := errWriter{rec}
	rh.handleLogin(w, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %v; want %v", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleLogout_WriteError_UnauthorizedPath(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{checkToken: func(r *http.Request) (string, string, error) { return "", "", errors.New("bad") }}}
	req := httptest.NewRequest(http.MethodDelete, "/auth", nil)
	rec := httptest.NewRecorder()
	w := errWriter{rec}
	rh.handleLogout(w, req)
	// First WriteHeader(401) remains in effect
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %v; want %v", rec.Code, http.StatusUnauthorized)
	}
}

func TestHandleLogout_RevokeError_WriteError(t *testing.T) {
	rh := RequestHandler{auth: fakeAuth{
		checkToken:  func(r *http.Request) (string, string, error) { return "abc", "user", nil },
		revokeToken: func(token string) error { return errors.New("cannot revoke") },
	}}
	req := httptest.NewRequest(http.MethodDelete, "/auth", nil)
	rec := httptest.NewRecorder()
	w := errWriter{rec}
	rh.handleLogout(w, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %v; want %v", rec.Code, http.StatusUnauthorized)
	}
}
