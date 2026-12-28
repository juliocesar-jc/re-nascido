package panel

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBlockedGreetChangesNothing(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "friends.json")
	r := roster{}
	r.open(file, nil)
	r.add(Friend{ID: "key", IP: "10.0.0.2", Name: "Ana", Access: accessBlock})
	r.mu.Lock()
	r.data.Friends[0].Seen = 123
	r.mu.Unlock()
	os.Remove(file) // no write at all for a blocked knock
	access, known := r.greet("key", "Other", "10.0.0.9")
	if !known || access != accessBlock || r.data.Friends[0].Name != "Ana" || r.data.Friends[0].IP != "10.0.0.2" {
		t.Fatalf("%s %v %+v", access, known, r.data.Friends[0])
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("greet wrote the roster for a blocked friend")
	}
}
