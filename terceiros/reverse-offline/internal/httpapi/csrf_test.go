package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrowserRequestsRefused(t *testing.T) {
	s := &Server{Lobby: nil}
	r := httptest.NewRequest("POST", "http://127.0.0.1:5080/v1/matchmaking/ticket", strings.NewReader(`{}`))
	r.Host = "127.0.0.1:5080"
	r.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin request: %d", w.Code)
	}
	if !browserSimplePost(func() *http.Request {
		q := httptest.NewRequest("POST", "http://127.0.0.1/v1/gameSession/members", strings.NewReader("x"))
		q.Header.Set("Content-Type", "text/plain; charset=UTF-8")
		return q
	}()) {
		t.Fatal("text/plain form POST was allowed")
	}
	if browserSimplePost(func() *http.Request {
		q := httptest.NewRequest("POST", "http://127.0.0.1/v1/gameSession/members", strings.NewReader("{}"))
		q.Header.Set("Content-Type", "application/json")
		return q
	}()) {
		t.Fatal("JSON request was refused")
	}
}
