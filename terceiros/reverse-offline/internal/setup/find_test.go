package setup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFindExternal(t *testing.T) {
	put := func(root string, files map[string]string) string {
		for n, s := range files {
			p := filepath.Join(root, filepath.FromSlash(n))
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(s), 0o644)
		}
		return root
	}
	pak, opt := mainPak, "xx"+string(serverOption)+"yy"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"in the root":        {map[string]string{"Re Verse/" + pak: "", "Re Verse/Jogo.exe": opt}, "Re Verse/Jogo.exe"},
		"in a folder inside": {map[string]string{"Downloads/Resident Evil/ReVerse/" + pak: "", "Downloads/Resident Evil/ReVerse/" + gameExe: ""}, "Downloads/Resident Evil/ReVerse/" + gameExe},
		"another game":       {map[string]string{"Jogos/RE4/" + pak: "", "Jogos/RE4/re4.exe": "nothing"}, ""},
		"the second one":     {map[string]string{"Jogos/RE4/" + pak: "", "Jogos/RE4/re4.exe": "nothing", "Jogos/Verse/" + pak: "", "Jogos/Verse/a.exe": opt}, "Jogos/Verse/a.exe"},
		"Steam's":            {map[string]string{"Steam/steamapps/common/x/" + pak: "", "Steam/steamapps/common/x/" + gameExe: ""}, ""},
		"too deep":           {map[string]string{"a/b/c/" + pak: "", "a/b/c/" + gameExe: ""}, ""},
	} {
		root := put(t.TempDir(), c.files)
		want := ""
		if c.want != "" {
			want = filepath.Join(root, filepath.FromSlash(c.want))
		}
		if got := FindExternal([]string{root}, time.Minute); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if FindExternal([]string{put(t.TempDir(), map[string]string{"x/" + pak: "", "x/" + gameExe: ""})}, 0) != "" {
		t.Error("went on after the time was over")
	}
}

func TestCheckGameDirRequiresPak(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Reverse.exe"), []byte("x"), 0o644)
	if _, err := FindExe(dir); err == nil {
		t.Fatal("FindExe accepted an exe without re_chunk_000.pak")
	}
	if err := CheckGameDir(dir); err == nil {
		t.Fatal("CheckGameDir accepted a folder without re_chunk_000.pak")
	}
}
