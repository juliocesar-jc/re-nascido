package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"renascido/internal/panel"
)

// flow is the launcher with the real panel behind it, without its window.
type flow struct {
	t *testing.T
	u *ui
	p *panel.Panel
}

func newFlow(t *testing.T) *flow {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "config", "templates"), 0o755)
	os.WriteFile(filepath.Join(root, "config", "templates", "host.json"), []byte(`{"usercmd_synth":{"mode":"roam"},"stage":0}`), 0o644)
	p := &panel.Panel{Root: root}
	f := &flow{t, made(&ui{lang: "pt", h: Host{Do: p.Do}, w: &window{}, inbox: make(chan func(), 64), start: time.Now(), sel: map[string]int{}}), p}
	f.status()
	return f
}

func (f *flow) ask() status {
	var st status
	if err := decode(f.u.h.Do("status", nil), &st); err != nil {
		f.t.Fatal(err)
	}
	return st
}

func (f *flow) status() { f.u.take(f.ask()) }

func (f *flow) run(d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		f.u.tick()
	}
}

func (f *flow) file() string {
	b, _ := os.ReadFile(filepath.Join(f.p.Root, "config", "panel_settings.json"))
	return string(b)
}

func (f *flow) level(i int) { f.u.levelRows()[0].set(i) }

func (f *flow) at(what string, level int) {
	f.t.Helper()
	f.run(500 * time.Millisecond) // long enough to be saved
	f.status()
	if r := f.u.levelRows(); r[0].at != level {
		f.t.Errorf("%s: at %d, want %d", what, r[0].at, level)
	}
}

// The way of the player: make a difficulty of their own, go to another, and find it again after opening the launcher anew.
func TestOwnLevelAllTheWay(t *testing.T) {
	f := newFlow(t)
	f.at("as it comes", 2)
	f.level(4)
	f.at("own", 4)
	for _, r := range f.u.levelRows() {
		if r.id == "fino_roll" {
			r.set(7)
		}
	}
	f.at("changed", 4)
	f.level(1)
	f.at("medium", 1)
	if !strings.Contains(f.file(), "own_bot") {
		t.Error("the player's own was not kept:", f.file())
	}
	again := &flow{t, made(&ui{lang: "pt", h: f.u.h, w: &window{}, inbox: make(chan func(), 64), start: time.Now(), sel: map[string]int{}}), f.p}
	again.status()
	again.level(4)
	again.at("own again", 4)
	if again.u.set.Bot.Roll != .35 {
		t.Error("it came back with", again.u.set.Bot.Roll)
	}
}

// What the launcher asked for before a save and hears of after it does not undo the choice.
func TestLateStatusUndoesNothing(t *testing.T) {
	f := newFlow(t)
	before, late := f.u.wrote.Load(), f.ask()
	f.level(0)
	f.u.set.NoPacks = true
	f.u.changed()
	f.run(500 * time.Millisecond)
	f.u.takeAsked(late, before)
	if f.u.levelRows()[0].at != 0 || !f.u.set.NoPacks {
		t.Error("an old answer undid the choice")
	}
	f.u.set.NoPass = true // and the next change would have saved it so
	f.u.changed()
	f.at("after another change", 0)
	if !f.u.set.NoPacks || !f.u.set.NoPass || !strings.Contains(f.file(), `"no_packs": true`) {
		t.Error("lost:", f.file())
	}
}

// The launcher and the panel over the game begin a custom difficulty with the same numbers, and those of the creature
// survive a turn through ours, in either of them.
func TestTheCreaturesNumbersAreKept(t *testing.T) {
	f := newFlow(t)
	for i := range levels {
		f.level(i)
		f.at("ours", i)
		here := f.u.set.Bot.tuned
		f.p.Do("save", map[string]any{"mode": "host", "own_level": false, "bot": map[string]any{"miss_chance": .5}}) // not ours any more
		f.level((i + 1) % 4)
		f.at("another", (i+1)%4)
		f.level(i)
		f.at("back", i)
		if !alike(here, tunes[i]) || !alike(f.u.set.Bot.tuned, tunes[i]) {
			t.Errorf("difficulty %d: %+v, the panel's %+v", i, tunes[i], f.u.set.Bot.tuned)
		}
	}
	f.level(4)
	f.u.fineBow = true
	for _, r := range f.u.levelRows() {
		if r.id == "fino_bow_rest" {
			r.set(25)
		}
	}
	f.at("changed", 4)
	f.level(2)
	f.at("hard", 2)
	f.level(4)
	f.at("own again", 4)
	if f.u.set.Bot.BowRest != 2.5 || !strings.Contains(f.file(), `"bow_rest": 2.5`) {
		t.Errorf("rest %v", f.u.set.Bot.BowRest)
	}
}
