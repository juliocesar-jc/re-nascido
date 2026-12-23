package httpapi

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reverse-offline/internal/lobby"
)

// Without config/aviso.txt nothing changes; with it, each line is the name of one sender.
func TestNotice(t *testing.T) {
	root := t.TempDir()
	s := &Server{Root: root, Lobby: lobby.New(root, 2, 15, 0)}
	ask := func(m, u, body string) string {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, request(m, u, strings.NewReader(body)))
		return w.Body.String()
	}
	const req, msg = "/v2/relationship/friend/request?requestType=RECEIVED", "/v1/messaging/message?messageType=GAME_INV"
	if a, b := ask("GET", req, ""), ask("GET", msg, ""); strings.Contains(a+b, "aviso-") {
		t.Fatalf("notice without a file: %s %s", a, b)
	}
	os.MkdirAll(filepath.Join(root, "config"), 0o755)
	os.WriteFile(filepath.Join(root, "config", "aviso.txt"), []byte("\ufeffServidor de teste\r\n\r\nJogo às 21h\r\n"), 0o644)
	if a := ask("GET", req, ""); !strings.Contains(a, "aviso-2") || strings.Contains(a, "aviso-3") {
		t.Errorf("friend requests: %s", a)
	}
	if a := ask("GET", "/v2/relationship/friend/request?requestType=SENT", ""); strings.Contains(a, "aviso-") {
		t.Errorf("sent requests: %s", a)
	}
	if a := ask("GET", msg, ""); !strings.Contains(a, "aviso-1") || !strings.Contains(a, "GAME_INV") {
		t.Errorf("messages: %s", a)
	}
	a := ask("POST", "/v1/nickname/by_match/x", `{"ids":["aviso-1","aviso-2"]}`)
	if !strings.Contains(a, "Servidor de teste") || !strings.Contains(a, "Jogo") {
		t.Errorf("names: %s", a)
	}
}
