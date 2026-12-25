package panel

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"reverse-offline/internal/httpapi"
)

func TestHostAnswers(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == httpapi.StatePath {
			w.Write([]byte(`{"app":"RE-NASCIDO","sala":"","na_sala":0}`))
		}
	}))
	defer ok.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("hello")) }))
	defer other.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0") // hangs up at once, as the server does with uninvited people
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	for url, want := range map[string]bool{ok.URL: true, other.URL: false, "http://" + l.Addr().String(): false} {
		if hostAnswers(url) != want {
			t.Error(url, "want", want)
		}
	}
}
