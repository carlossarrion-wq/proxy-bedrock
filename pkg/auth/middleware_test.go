package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type errorBody struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    int    `json:"code"`
	} `json:"error"`
}

// runMiddleware ejecuta el middleware sin BD: solo es válido para caminos
// que fallan antes de consultar la base de datos.
func runMiddleware(t *testing.T, headers map[string]string) (*httptest.ResponseRecorder, errorBody) {
	t.Helper()

	am := NewAuthMiddleware(nil, testConfig())
	nextCalled := false
	handler := am.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if nextCalled {
		t.Fatal("next handler must not be called on auth failure")
	}

	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not valid JSON: %v (body=%q)", err, rec.Body.String())
	}
	return rec, body
}

func TestMiddleware_MissingHeaders(t *testing.T) {
	rec, body := runMiddleware(t, nil)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if body.Error.Type != "missing_auth" {
		t.Fatalf("expected missing_auth, got %q", body.Error.Type)
	}
}

func TestMiddleware_InvalidAuthorizationHeader(t *testing.T) {
	rec, body := runMiddleware(t, map[string]string{"Authorization": "Basic abc123"})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if body.Error.Type != "invalid_header" {
		t.Fatalf("expected invalid_header, got %q", body.Error.Type)
	}
}

func TestMiddleware_MalformedBearerToken(t *testing.T) {
	_, body := runMiddleware(t, map[string]string{"Authorization": "Bearer not-a-jwt"})

	if body.Error.Type != "token_decode_failed" {
		t.Fatalf("expected token_decode_failed, got %q", body.Error.Type)
	}
}

func TestMiddleware_XAPIKeyTakesPriorityOverAuthorization(t *testing.T) {
	// Regresión de BUG-FIX-DUAL-HEADERS.md: si llegan ambos headers se debe usar x-api-key.
	// Authorization "Basic ..." produciría invalid_header si se usara; que el error sea
	// token_decode_failed demuestra que se procesó x-api-key.
	_, body := runMiddleware(t, map[string]string{
		"Authorization": "Basic abc123",
		"x-api-key":     "not-a-jwt",
	})

	if body.Error.Type != "token_decode_failed" {
		t.Fatalf("x-api-key should take priority, got error type %q", body.Error.Type)
	}
}

func TestMiddleware_RateLimitByIP(t *testing.T) {
	rl := NewRateLimiterWithConfig(2, 100, time.Minute, time.Minute)
	for i := 0; i < 2; i++ {
		rl.RecordFailedAttempt("1.2.3.4", "")
	}
	if allowed, _ := rl.CheckIP("1.2.3.4"); allowed {
		t.Fatal("IP should be blocked after exceeding max attempts")
	}
	if allowed, _ := rl.CheckIP("5.6.7.8"); !allowed {
		t.Fatal("other IPs must not be affected")
	}
}

func TestGetClientIP_RemoteAddr(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.10:5555"

	if got := getClientIP(req); got != "192.168.1.10" {
		t.Fatalf("expected 192.168.1.10, got %q", got)
	}
}

func TestRequireGroups(t *testing.T) {
	mw := RequireGroups([]string{"Admins"})
	called := false
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))

	// Sin usuario en contexto -> 401
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized || called {
		t.Fatalf("expected 401 without user, got %d (called=%v)", rec.Code, called)
	}
}
