package sfx

import (
	"os"
	"testing"
	"time"

	"renascido/internal/wem"
)

// With RENASCIDO_GAME set to a copy of the game, every sound it should give has to come out.
func TestFromGame(t *testing.T) {
	dir := os.Getenv("RENASCIDO_GAME")
	if dir == "" {
		t.Skip("no copy of the game: set RENASCIDO_GAME")
	}
	from := time.Now()
	got, err := FromGame(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("read in %v", time.Since(from))
	for id := range fromGame {
		n := len(got[id])
		if n < Rate/100 || n > Rate*6 {
			t.Errorf("%s: %d samples", names[id], n)
		}
		top := 0
		for _, v := range got[id] {
			top = max(top, int(v), -int(v))
		}
		t.Logf("%-8s %.2f s, peak %.2f", names[id], float64(n)/Rate, float64(top)/32767)
	}
}

func TestBrokenFromGame(t *testing.T) {
	if _, err := FromGame(t.TempDir()); err == nil {
		t.Error("sounds out of an empty folder")
	}
	for _, bad := range [][]byte{nil, []byte("BKHD"), []byte("DIDX\xff\xff\xff\x7f"), []byte("DIDX\x0c\x00\x00\x00aaaabbbbcccc")} {
		if n := len(bankSounds(bad)); n != 0 {
			t.Errorf("%q: %d sounds", bad, n)
		}
	}
	for _, bad := range [][]byte{nil, []byte("RIFF\x00\x00\x00\x00WAVE"), []byte("RIFF\x00\x00\x00\x00WAVEfmt \xff\xff\xff\x7f")} {
		if _, err := wem.Decode(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}
