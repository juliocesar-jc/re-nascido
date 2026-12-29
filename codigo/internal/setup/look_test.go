package setup

import (
	"os"
	"path/filepath"
	"testing"
)

// look in a made-up Steam folder.
func TestLook(t *testing.T) {
	steam := t.TempDir()
	put := func(text string, p ...string) {
		f := filepath.Join(append([]string{steam}, p...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if v := look("", 0); v.Steam {
		t.Error(v)
	}
	if v := look(steam, 7); !v.Steam || !v.SteamOpen || v.Game != "" || v.Address != "" {
		t.Errorf("%+v", v)
	}
	put("x", "steamapps", "common", defaultDir, gameExe)
	put("\"AppState\"\n{\n\t\"StateFlags\"\t\t\"1026\"\n\t\"installdir\"\t\t\""+defaultDir+"\"\n\t\"buildid\"\t\t\"11027038\"\n}\n", "steamapps", "appmanifest_"+AppID+".acf")
	put("\t\"LaunchOptions\"\t\t\"-w /Rebe/HjmUriStr:http://26.1.2.3:5080 -x\"\n", "userdata", "7", "config", "localconfig.vdf")
	put("\t\"LaunchOptions\"\t\t\"/Rebe/HjmUriStr:http://127.0.0.1:5080\"\n", "userdata", "8", "config", "localconfig.vdf")
	v := look(steam, 7)
	if v.Ready || v.Build != KnownBuild || v.Visual || v.Address != "26.1.2.3:5080" {
		t.Errorf("%+v", v)
	}
	put("\"StateFlags\"\t\t\"4\"\n", "steamapps", "appmanifest_"+AppID+".acf")
	fakeGame(t, filepath.Join(steam, "steamapps", "common", defaultDir))
	if err := AddVisual(filepath.Join(steam, "steamapps", "common", defaultDir)); err != nil {
		t.Fatal(err)
	}
	if v = look(steam, 8); !v.Ready || !v.Visual || v.Address != "127.0.0.1:5080" {
		t.Errorf("%+v", v)
	}
}
