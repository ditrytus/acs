package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func guardedOK() http.Handler {
	return guard("http://127.0.0.1:7300")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func TestGuardRefusesCrossOriginPost(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/T-1/note", strings.NewReader(`{"text":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	guardedOK().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestGuardRefusesFormEncodedPost(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/T-1/note", strings.NewReader(`text=hi`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	guardedOK().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestGuardPassesSameOriginJSONPost(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/T-1/note", strings.NewReader(`{"text":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:7300")
	rec := httptest.NewRecorder()
	guardedOK().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestGuardPassesGetFromAnyOrigin(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	guardedOK().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusOK)
	}
}
