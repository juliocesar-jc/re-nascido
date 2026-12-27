package panel

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"reverse-offline/internal/save"
	"reverse-offline/internal/setup"
	"reverse-offline/internal/tracker"
)

// RENASCIDO_SAVE=<copy of a real save> runs the whole cycle in a fake Steam folder.
func TestConta(t *testing.T) {
	src := os.Getenv("RENASCIDO_SAVE")
	if src == "" || tracker.GameRunning() {
		t.Skip()
	}
	real, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	s, err := save.Decode(real)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "data00-1.bin")
	os.WriteFile(path, real, 0o644)
	old := saveFile
	defer func() { saveFile = old }()
	saveFile = func() (string, uint32, error) { return path, s.Account, nil }
	p := &Panel{Root: t.TempDir()}
	now := func() *save.Save {
		s, _, err := save.Read(path, s.Account)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	same := func() bool { b, _ := os.ReadFile(path); return bytes.Equal(b, real) }

	if p.maxed() || p.refill() != "" || !same() {
		t.Fatal("must be off, and touch nothing, by default")
	}
	if _, err := p.maxOff(); err == nil || !same() {
		t.Fatal("nothing to restore, but it changed something")
	}
	for range 2 { // the second press must not replace the kept progress
		if _, err := p.maxOn(); err != nil || !p.maxed() || now().RP() != save.MaxRP || now().CP() != save.MaxCP {
			t.Fatal(err)
		}
	}
	os.WriteFile(path, real, 0o644) // as if the points were spent
	if p.refill() == "" || now().RP() != save.MaxRP {
		t.Fatal("not topped up")
	}
	if _, err := p.maxOff(); err != nil || p.maxed() || !same() {
		t.Fatal("the original save did not come back", err)
	}
	other := filepath.Join(t.TempDir(), "x.bin")
	os.WriteFile(other, real, 0o644)
	saveFile = func() (string, uint32, error) { return other, s.Account + 1, nil }
	if _, err := p.maxOn(); err == nil || p.maxed() {
		t.Fatal("accepted another account's save")
	}
}

// The same with games in chosen folders: each keeps its own progress, and the Steam save is never looked at.
func TestContaExterno(t *testing.T) {
	src := os.Getenv("RENASCIDO_SAVE")
	if src == "" || tracker.GameRunning() {
		t.Skip()
	}
	real, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	old := saveFile
	defer func() { saveFile = old }()
	saveFile = func() (string, uint32, error) { t.Error("looked at the Steam save"); return "", 0, os.ErrNotExist }
	p := &Panel{Root: t.TempDir()}
	game := func() (setup.Source, string) {
		dir := t.TempDir()
		f := filepath.Join(dir, "Profile", "X", "Saves", "win64_save", "data00-1.bin")
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, real, 0o644)
		exe := filepath.Join(dir, "Jogo.exe")
		os.WriteFile(exe, nil, 0o644)
		return setup.Source{External: true, Exe: exe}, f
	}
	a, fa := game()
	b, fb := game()
	same := func(f string) bool { got, _ := os.ReadFile(f); return bytes.Equal(got, real) }
	p.src = a
	if p.maxed() || !same(fa) {
		t.Fatal("must be off by default")
	}
	if _, err := p.maxOn(); err != nil || !p.maxed() || same(fa) || !same(fb) {
		t.Fatal(err)
	}
	os.WriteFile(fa, real, 0o644) // as if the points were spent
	if p.refill() == "" || same(fa) {
		t.Fatal("not topped up")
	}
	if p.src = b; p.maxed() {
		t.Fatal("the other folder's option is on")
	}
	if _, err := p.maxOff(); err == nil || !same(fb) {
		t.Fatal("restored another folder's progress")
	}
	p.src = a
	if _, err := p.maxOff(); err != nil || p.maxed() || !same(fa) {
		t.Fatal("the original save did not come back", err)
	}
}

// Restoring kept progress must still work when the current save was erased or corrupted.
func TestContaRestoreMissing(t *testing.T) {
	src := os.Getenv("RENASCIDO_SAVE")
	if src == "" || tracker.GameRunning() {
		t.Skip()
	}
	real, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	s, err := save.Decode(real)
	if err != nil {
		t.Fatal(err)
	}
	old := saveFile
	defer func() { saveFile = old }()
	// Steam: known account, file deleted after maxOn.
	steamPath := filepath.Join(t.TempDir(), "data00-1.bin")
	os.WriteFile(steamPath, real, 0o644)
	saveFile = func() (string, uint32, error) { return steamPath, s.Account, nil }
	p := &Panel{Root: t.TempDir()}
	if _, err := p.maxOn(); err != nil {
		t.Fatal(err)
	}
	os.Remove(steamPath)
	if !p.maxed() {
		t.Fatal("kept original no longer seen with the save missing")
	}
	if _, err := p.maxOff(); err != nil {
		t.Fatalf("restore with missing save: %v", err)
	}
	if got, _ := os.ReadFile(steamPath); !bytes.Equal(got, real) {
		t.Fatal("missing save was not restored")
	}
	// External: corrupt save and missing save.
	saveFile = func() (string, uint32, error) { t.Error("looked at the Steam save"); return "", 0, os.ErrNotExist }
	dir := t.TempDir()
	f := filepath.Join(dir, "Profile", "X", "Saves", "win64_save", "data00-1.bin")
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, real, 0o644)
	exe := filepath.Join(dir, "Jogo.exe")
	os.WriteFile(exe, nil, 0o644)
	p2 := &Panel{Root: t.TempDir()}
	p2.useSource(Settings{Source: "external", GameExe: exe})
	if _, err := p2.maxOn(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f, []byte("corrupted"), 0o644)
	if !p2.maxed() {
		t.Fatal("kept original no longer seen with a corrupt save")
	}
	if _, err := p2.maxOff(); err != nil {
		t.Fatalf("restore with corrupt save: %v", err)
	}
	if got, _ := os.ReadFile(f); !bytes.Equal(got, real) {
		t.Fatal("corrupt save was not restored")
	}
}
