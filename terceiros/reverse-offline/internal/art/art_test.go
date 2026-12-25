package art

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestTexture(t *testing.T) {
	b := make([]byte, 56+8)
	copy(b, "TEX\x00")
	le := binary.LittleEndian
	le.PutUint16(b[8:], 4)
	le.PutUint16(b[10:], 4)
	le.PutUint32(b[16:], 72)
	le.PutUint64(b[40:], 56)
	le.PutUint32(b[48:], 8)
	le.PutUint16(b[56:], 0xF800) // red, then blue in the second pixel
	le.PutUint16(b[58:], 0x001F)
	b[60] = 1 << 2
	m, err := texture(b, 1)
	if err != nil || m.Pix[2] != 255 || m.Pix[0] != 0 || m.Pix[4] != 255 || m.Pix[6] != 0 {
		t.Fatal(m, err)
	}
	for _, cut := range []int{0, 20, 55, 63} {
		if _, err := texture(b[:cut], 1); err == nil {
			t.Errorf("%d bytes accepted", cut)
		}
	}
	le.PutUint64(b[40:], 1<<63)
	if _, err := texture(b, 1); err == nil {
		t.Error("offset outside the file accepted")
	}
}

// With RENASCIDO_JOGO=<game folder>: every scene is where we say it is.
func TestScenes(t *testing.T) {
	dir := os.Getenv("RENASCIDO_JOGO")
	if dir == "" {
		t.Skip("no game folder")
	}
	for _, n := range []string{Precinct, Baker, Village, Street, Heroes, Tyrant, Partners, Squad, Fight, Hall, Dinner, Fire} {
		if m, err := Scene(dir, n, .4); err != nil || m.W < 1900 {
			t.Error(n, err)
		}
	}
}
