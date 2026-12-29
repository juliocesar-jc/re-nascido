package launcher

import (
	"os"

	"path/filepath"
	"regexp"
	"testing"
)

func TestWords(t *testing.T) {
	blanks := regexp.MustCompile(`\{\d\}`)
	for k, w := range words {
		for l, s := range w {
			if s == "" || len(blanks.FindAllString(s, -1)) != len(blanks.FindAllString(w[0], -1)) {
				t.Errorf("%s in language %d: %q", k, l, s)
			}
		}
	}
	files, _ := filepath.Glob("*_windows.go")
	use := regexp.MustCompile(`u\.(?:tr|count|sure)\(([^)]*)`)
	key := regexp.MustCompile(`"([a-z][a-z0-9]*_[a-z0-9_]+)"`)
	n := 0
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, m := range use.FindAllStringSubmatch(string(b), -1) {
			for _, k := range key.FindAllStringSubmatch(m[1], -1) {
				if n++; words[k[1]][0] == "" {
					t.Errorf("%s: no text for %q", f, k[1])
				}
			}
		}
	}
	if n < 60 {
		t.Errorf("only %d uses found", n)
	}
}

func TestTranslate(t *testing.T) {
	for in, want := range map[string]string{
		"Servidor ligado, abrindo o jogo pela Steam. Pontos completos.":                 "Server running, opening the game through Steam. Points topped up.",
		"Servidor não ligou: a porta 5080 ou a UDP 5070 está em uso por outro programa": "The server did not start: port 5080 or UDP 5070 is in use by another program",
		"Servidor desligado.": "Server stopped.",
		"Jogo":                "Game",
		"Feche o jogo antes.": "Close the game first.",
	} {
		if got := translate("en", in); got != want {
			t.Errorf("%q", got)
		}
		if translate("pt", in) != in {
			t.Error("Portuguese was changed")
		}
	}
}

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"26.1.2.3": "26.1.2.3", " 26.20.30.40\r\n": "26.20.30.40", "Entra aqui: 100.64.0.7:5090, valeu": "100.64.0.7:5090",
		"192.168.0.1": "192.168.0.1", "26.1.2": "", "26.1.2.300": "", "": "",
	} {
		if got := address(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestPrefs(t *testing.T) {
	var p prefs
	p.Bot.setLevel(levels[2])
	if p.Bot.level() != levels[2] {
		t.Error(p.Bot.level())
	}
	b := p.body()
	if f, ok := b["friends"].([]any); !ok || len(f) != 0 { // without it, the last friend could not be removed
		t.Error(b["friends"])
	}
	if r := b["bot"].(map[string]any)["burst"].([]any); r[1].(float64) != 10 {
		t.Error(r)
	}
}

// Leaving asks first only when a friend would be cut off.
func TestAnyoneHere(t *testing.T) {
	for state, want := range map[string]bool{"menu": true, "queue": true, "room": true, "match": true, "silent": true, "left": false, "dropped": false, "": false} {
		if anyoneHere([]guest{{Name: "Leon", State: "left"}, {Name: "Claire", State: state}}) != want {
			t.Errorf("%q: want %v", state, want)
		}
	}
	if anyoneHere(nil) {
		t.Error("nobody is somebody")
	}
}

func TestNightmareLevel(t *testing.T) {
	if len(levels) != 4 || levels[3].AI != 3 {
		t.Fatalf("level table: %+v", levels)
	}
	// Nightmare is as players want it: a change to any of these is a mistake.
	if levels[3] != (level{.03, .16, 9.2, 11, .25, .22, .90, 36, 3.9, 1.8, 7, 14, 34, .29, 4.8, 1.0, 3}) {
		t.Errorf("nightmare changed: %+v", levels[3])
	}
	var p prefs
	p.Bot.setLevel(levels[3])
	if p.Bot.level() != levels[3] || p.Bot.AILevel != 3 {
		t.Fatalf("nightmare level: %+v", p.Bot)
	}
	for i := 0; i < 3; i++ {
		if !(levels[i+1].Miss < levels[i].Miss && levels[i+1].SkillChance > levels[i].SkillChance && levels[i+1].React < levels[i].React) {
			t.Errorf("difficulty %d not harder than %d: %+v vs %+v", i+1, i, levels[i+1], levels[i])
		}
	}
}
