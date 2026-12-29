package update

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	order := []string{"rubbish", "v0.9.9", "v1.0.0-rc", "1.0.0-rc2", "v1.0.0-rc10", "v1.0.0", "1.0.1-rc", "v1.0.1", "v1.10.0"}
	for i, a := range order {
		for j, b := range order {
			if Newer(a, b) != (i > j) {
				t.Errorf("Newer(%s, %s) = %v", a, b, !(i > j))
			}
		}
	}
	if _, ok := parse(Version); !ok {
		t.Error("the version of this program is not one")
	}
	for v, want := range map[string]string{"1.0.0-rc2": "1.0.0 RC2", "v1.0.0-rc": "1.0.0 RC", "1.0.0": "1.0.0"} {
		if Shown(v) != want {
			t.Error(v, Shown(v))
		}
	}
}

func TestChoose(t *testing.T) {
	sum := strings.Repeat("a", 64)
	asset := func(name, digest string) string {
		return `{"name":"` + name + `","size":5,"digest":"` + digest + `","browser_download_url":"https://github.com/x"}`
	}
	good := asset(Asset, "sha256:"+sum)
	list := `[{"tag_name":"v9.0.0","draft":true,"assets":[` + good + `]},
		{"tag_name":"v8.0.0","assets":[` + asset("other.exe", "sha256:"+sum) + `]},
		{"tag_name":"v7.0.0","assets":[` + asset(Asset, "") + `]},
		{"tag_name":"v1.0.0","assets":[` + good + `]},{"tag_name":"v1.0.0-rc3","assets":[` + good + `]}]`
	if r, err := choose([]byte(list), "1.0.0-rc2"); err != nil || r == nil || r.Version != "1.0.0" {
		t.Errorf("%+v %v", r, err)
	}
	if r, err := choose([]byte(list), "1.0.0"); err != nil || r != nil {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := choose([]byte(`{"message":"Not Found"}`), "1.0.0"); err == nil {
		t.Error("an error page is not a list")
	}
}

// Test versions are never offered, whichever of the two marks gives them away.
func TestChooseOnlyFinal(t *testing.T) {
	release := func(tag, marks string) string {
		return `{"tag_name":"` + tag + `",` + marks + `"assets":[{"name":"` + Asset + `","size":5,"digest":"sha256:` +
			strings.Repeat("a", 64) + `","browser_download_url":"https://github.com/x"}]}`
	}
	const pre, draft = `"prerelease":true,`, `"draft":true,`
	for _, c := range []struct {
		name, current, want string
		list                []string
	}{
		{"newer candidate", "1.0.0", "", []string{release("v1.0.1-rc1", pre)}},
		{"candidate not marked", "1.0.0", "", []string{release("v1.0.1-rc1", "")}},
		{"other suffix not marked", "1.0.0", "", []string{release("v1.0.1-beta", "")}},
		{"final tag marked as test", "1.0.0", "", []string{release("v1.0.1", pre)}},
		{"draft", "1.0.0", "", []string{release("v1.0.1", draft)}},
		{"from the last candidate", "1.0.0-rc7", "1.0.0", []string{release("v1.0.0", "")}},
		{"from a candidate, newer candidate", "1.0.0-rc6", "", []string{release("v1.0.0-rc7", "")}},
		{"final below a candidate", "1.0.0", "1.0.1", []string{release("v1.0.2-rc1", pre), release("v1.0.1", "")}},
	} {
		r, err := choose([]byte("["+strings.Join(c.list, ",")+"]"), c.current)
		got := ""
		if r != nil {
			got = r.Version
		}
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
}

// A file that is not the published one never gets its final name.
func TestKeep(t *testing.T) {
	body := "program"
	h := sha256.Sum256([]byte(body))
	r := &Release{sum: hex.EncodeToString(h[:]), size: int64(len(body))}
	for text, ok := range map[string]bool{body: true, "Program": false, body + "x": false, "": false} {
		f := filepath.Join(t.TempDir(), "x.exe")
		err := r.keep(strings.NewReader(text), f)
		if _, there := os.Stat(f); (err == nil) != ok || (there == nil) != ok {
			t.Errorf("%q: %v %v", text, err, there)
		}
		if left, _ := os.ReadDir(filepath.Dir(f)); !ok && len(left) != 0 {
			t.Error("left something behind")
		}
	}
}

func TestTrusted(t *testing.T) {
	for s, want := range map[string]bool{"https://github.com/a": true, "https://release-assets.githubusercontent.com/a": true,
		"http://github.com/a": false, "https://github.com.example.com/a": false, "https://evilgithubusercontent.com/a": false} {
		if u, _ := url.Parse(s); trusted(u) != want {
			t.Error(s)
		}
	}
}

// A later build of the same version replaces the installed one; an older or equal one, or a build made by hand, not.
func TestNewerBuild(t *testing.T) {
	defer func(b string) { Built = b }(Built)
	for _, c := range []struct {
		built, installed string
		want             bool
	}{
		{"202612281630", "", true}, // installed before builds were noted
		{"202612281630", "202612281134", true},
		{"202612281630", "202612281630", false},
		{"202612281134", "202612281630", false},
		{"", "", false},
		{"", "202612281630", false},
	} {
		Built = c.built
		if got := NewerBuild(c.installed); got != c.want {
			t.Errorf("built %q over installed %q: %v", c.built, c.installed, got)
		}
	}
}
