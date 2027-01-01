package launcher

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
)

// Every choice of the chat over the game has to change the picture at its side, at once. RENASCIDO_TELAS and RENASCIDO_JOGO
// are as in TestFriendPictures.
func TestChatSample(t *testing.T) {
	t.Parallel()
	runtime.LockOSThread()
	dir, game := os.Getenv("RENASCIDO_TELAS"), os.Getenv("RENASCIDO_JOGO")
	c, picture := paper(t, 1280, 720)
	w := &window{c: c}
	u := made(&ui{c: c, w: w, kit: canvas.NewKit(c), inbox: make(chan func(), 64), start: time.Now(), known: true, mx: -1, my: -1, scenes: map[string]*canvas.Picture{}, asked: map[string]bool{},
		h: Host{Do: func(string, map[string]any) map[string]any { return map[string]any{} }}})
	w.ui = u
	u.clock = func() time.Time { return clockAt }
	u.habitsRead, u.sceneDir, u.lang = true, game, "pt"
	f := newFake()
	states["list"](f)
	u.p, u.fs, u.reveal = f, f.set, true
	u.table, u.chat.field, u.shown = newTable(), newField(hub.MaxChat, false), map[string]bool{}
	u.st.Prepared, u.st.Setup.Supported, u.st.Setup.Game, u.set.PlayerName = true, true, or(game, "x"), "Pedro"
	u.sight = &sight{}
	u.takeSight(look(f, f.st))
	u.at("chatlook")
	waited := 0
	at := func(now float64) []byte { // the right half, where the sample is
		u.t, u.dt, u.pageAt, u.tabAt, u.menuAt, u.sceneAt, u.noteAt = now, 1, 0, 0, 0, 0, -99
		for range 2 {
			c.Frame(func() { c.Fill(canvas.Box(0, 0, c.W, c.H), canvas.RGB(0, 0, 0)); u.draw() })
			for range 20 {
				if game == "" || len(u.scenes) >= len(u.asked) || waited > 300 {
					break
				}
				waited++
				time.Sleep(10 * time.Millisecond)
				select {
				case f := <-u.inbox:
					f()
				default:
				}
			}
		}
		m, b := picture(), bytes.Buffer{}
		for y := 185; y < 430; y++ {
			b.Write(m.Pix[m.PixOffset(762, y):m.PixOffset(1190, y)])
		}
		return b.Bytes()
	}
	save := func(name string) {
		if dir == "" {
			return
		}
		o, err := os.Create(filepath.Join(dir, "amostra-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer o.Close()
		png.Encode(o, picture())
	}
	n := 0
	for i, r := range u.rows() {
		if r.kind == kSection || r.id == "other" { // the last one only asks for a key
			continue
		}
		n++
		u.sel[u.place()], u.selAt = i, 100
		if r.live == nil || r.set == nil || len(r.values) < 2 {
			t.Fatalf("%q shows nothing", r.id)
		}
		first := r.at
		// the moments where each choice can be seen: as it changes, while it writes, and after the time of the message
		moments := []float64{.45, 2.1, 5.6, 10.6}
		seen := map[string]int{}
		for v := range r.values {
			u.rows()[i].set(v)
			if u.sampleAt != u.t {
				t.Errorf("%q: the sample does not start again when it changes", r.id)
			}
			u.sampleAt = 100
			all := ""
			for k, m := range moments {
				all += string(at(100 + m))
				if k == 1 || r.id == "stay" {
					save(fmt.Sprintf("%s-%d-%d", r.id, v, k))
				}
			}
			if o, twice := seen[all]; twice {
				t.Errorf("%q: %q and %q look the same", r.id, r.values[o], r.values[v])
			}
			seen[all] = v
		}
		u.rows()[i].set(first)
	}
	if n < 7 {
		t.Error("choices are missing:", n)
	}
}
