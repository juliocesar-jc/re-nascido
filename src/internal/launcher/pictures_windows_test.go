package launcher

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"renascido/internal/achievements"
	"renascido/internal/canvas"
)

// TestPictures draws every screen at a fixed moment, to compare them by eye or pixel by pixel after a change to the
// drawing. It only runs when RENASCIDO_TELAS says where to write them; RENASCIDO_JOGO is a copy of the game, for its scenes.
func TestPictures(t *testing.T) {
	dir := os.Getenv("RENASCIDO_TELAS")
	if dir == "" {
		t.Skip("only when asked for")
	}
	runtime.LockOSThread()
	st := map[string]any{"prepared": true, "server": true, "online": true, "version": "1.0.2", "room": "4827",
		"guests":   []any{map[string]any{"id": "1", "name": "Marcos", "state": "match"}, map[string]any{"id": "2", "name": "Bia", "state": "left"}},
		"requests": []any{map[string]any{"id": "9", "name": "Rafa"}},
		"networks": []any{map[string]any{"ip": "26.1.2.3", "name": "Radmin VPN"}},
		"hosts":    []any{map[string]any{"id": "7", "name": "Lia"}},
		"settings": map[string]any{"player_name": "Pedro", "lang": "pt", "bots": 3, "overlay_key": "F8", "mode": "host", "port": 5080, "sound_cut": 30,
			"bot_names": []any{"A", "B", "C", "D", "E"}, "bot_chars": []any{"Leon", "Random", "Hunk", "Jill", "Ada"},
			"friends": []any{map[string]any{"id": "1", "name": "Marcos"}, map[string]any{"id": "2", "name": "Bia"}}},
		"setup": map[string]any{"supported": true, "game": os.Getenv("RENASCIDO_JOGO"), "external": true}}
	logo, _ := os.ReadFile("../panel/logo.png")
	for _, size := range [][2]int{{1280, 720}, {1500, 1000}} {
		c, picture := paper(t, size[0], size[1])
		w := &window{c: c}
		u := newUI(Host{Do: func(string, map[string]any) map[string]any { return st }, Logo: logo}, w)
		u.play = nil
		w.ui = u
		drain := func() {
			for more := true; more; {
				select {
				case f := <-u.inbox:
					f()
				default:
					more = false
				}
			}
		}
		for !u.known {
			time.Sleep(10 * time.Millisecond)
			drain()
		}
		for i := range achievements.Count {
			u.won = append(u.won, achievements.State{ID: fmt.Sprint(i + 1), Earned: i%2 == 0})
		}
		u.wish = map[string]bool{u.won[1].ID: true}
		n := 0
		shot := func(name string) {
			paint := func() {
				u.t, u.dt = 7.3, 1
				u.pageAt, u.tabAt, u.selAt, u.menuAt, u.sceneAt, u.leave = 0, 0, .1, 0, 0, 0
				c.Frame(func() {
					c.Fill(canvas.Box(0, 0, c.W, c.H), canvas.RGB(0, 0, 0))
					u.draw()
				})
			}
			paint()
			for i := 0; i < 500; i++ {
				missing := false
				for s := range u.asked {
					missing = missing || u.scenes[s] == nil
				}
				if !missing {
					break
				}
				time.Sleep(10 * time.Millisecond)
				drain()
			}
			paint()
			n++
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%d-%03d-%s.png", size[1], n, name)))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, picture())
			f.Close()
		}
		for _, lang := range []string{"pt", "en", "es"} {
			u.lang = lang
			u.set.OwnLevel = true
			for i := range u.items() {
				u.page, u.sel[""] = "", i
				shot("title-" + lang)
			}
			for _, page := range []string{"setup", "host", "friends", "bots", "advanced", "won", "options"} { // the list of servers has no rows: see TestFriendPictures
				for u.tab = 0; u.tab < 3; u.tab++ {
					if page != "options" && u.tab > 0 {
						break
					}
					u.page = page
					for i, r := range u.rows() {
						if r.kind == kSection || lang != "pt" && i%5 != 1 {
							continue
						}
						u.sel[u.place()], u.reveal, u.askAt = i, true, i%2
						u.usingPad, u.psPad = i%3 != 0, map[int]int{2: 5}[i%3]
						if r.kind == kText && lang == "pt" {
							u.edit, u.buf = r.id, []rune("Escrevendo ção")
						}
						shot(page + "-" + lang + "-" + r.id)
						u.edit = ""
					}
				}
			}
			u.tab, u.usingPad = 0, false
			u.page, u.lines, u.head = "read", []readLine{{"ok", "Servidor", "Ligado"}, {"warn", "Rede", "Sem VPN"}, {"bad", "Jogo", "Fechado"}, {"", "", "Uma linha"}}, "Leitura"
			shot("read-" + lang)
			u.page, u.mx, u.my, u.notice, u.noteAt = "host", c.W-20, 10, "Um aviso", 5
			u.st.RestartNeeded = lang == "en"
			for i, d := range []*dialog{nil, {text: "Uma pergunta comprida?", labels: []string{"Sim", "Não"}, sel: 1}, {text: "Esperando", waiting: true}, {text: "Esperando alguém", dots: true, labels: []string{"Desistir"}}} {
				u.box = d
				shot(fmt.Sprint("box-", lang, i))
			}
			u.box, u.mx, u.my, u.notice, u.st.RestartNeeded = nil, -1, -1, "", false
		}
	}
}

// paper is a canvas in memory and what is on it.
func paper(t *testing.T, w, h int) (*canvas.Canvas, func() *image.RGBA) {
	s, err := canvas.NewSheet(canvas.Software)
	if err != nil {
		t.Skip(err)
	}
	if err := s.Paint(float64(w), float64(h), 1, func() {}); err != nil {
		t.Skip(err)
	}
	s.Canvas.Resize(w, h)
	return s.Canvas, s.Image
}
