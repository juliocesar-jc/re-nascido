package achievements

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLocal(t *testing.T) {
	l := Local{filepath.Join(t.TempDir(), "a", "achievements.json")}
	earned := func() (n int) {
		list, err := l.List()
		if err != nil || len(list) != Count {
			t.Fatal(list, err)
		}
		for _, s := range list {
			if s.Earned {
				n++
			}
		}
		return n
	}
	if earned() != 0 {
		t.Error("nothing was won yet")
	}
	if l.Set(map[string]bool{"13": true}, time.Now()) == nil {
		t.Error("there is no 13")
	}
	at := time.Unix(1700000000, 0)
	if err := l.Set(map[string]bool{"6": true, "12": true, "1": false}, at); err != nil || earned() != 2 {
		t.Fatal(err, earned())
	}
	l.Set(map[string]bool{"6": true}, at.Add(time.Hour)) // already won: the day stays
	l.Set(map[string]bool{"12": false}, at)
	list, _ := l.List()
	if earned() != 1 || list[5] != (State{"6", true, 1700000000}) || list[11] != (State{ID: "12"}) {
		t.Error(list)
	}
	os.WriteFile(l.Path, []byte(`{"6":{"earned":true,"earned_time":5,"progress":3},"mine":{"earned":true}}`), 0o644)
	if err := l.Set(map[string]bool{"2": true}, at); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(l.Path); !strings.Contains(string(b), `"progress": 3`) || !strings.Contains(string(b), `"mine"`) {
		t.Error("lost what it does not know:", string(b))
	}
	os.WriteFile(l.Path, []byte(`[1]`), 0o644)
	if l.Set(map[string]bool{"2": true}, at) == nil {
		t.Error("wrote over a file it does not know")
	}
}

func TestDescribe(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "achievements.json")
	read := func() string { b, _ := os.ReadFile(f); return string(b) }
	if err := Describe(dir, "pt"); err != nil || strings.Count(read(), `"displayName": "`) != Count || !strings.Contains(read(), "Desafiante em Ascensão") {
		t.Fatal(err, read())
	}
	if Describe(dir, "en"); !strings.Contains(read(), "A Rising Challenger") {
		t.Error("the language did not change")
	}
	if Undescribe(dir); read() != "" {
		t.Error("left our list behind")
	}
	os.WriteFile(f, []byte("theirs"), 0o644)
	Describe(dir, "pt")
	Undescribe(dir)
	if read() != "theirs" {
		t.Error("touched a list that was there")
	}
}

func TestNames(t *testing.T) {
	for i := 1; i <= Count; i++ {
		for l, x := range names[strconv.Itoa(i)] {
			if x.Title == "" || x.About == "" {
				t.Error(i, l)
			}
		}
	}
}

func TestAdd(t *testing.T) {
	a, b := Local{filepath.Join(t.TempDir(), "a.json")}, Local{filepath.Join(t.TempDir(), "b.json")}
	a.Set(map[string]bool{"3": true, "4": true}, time.Unix(100, 0))
	b.Set(map[string]bool{"4": true, "5": true}, time.Unix(200, 0))
	if err := a.Add(b); err != nil {
		t.Fatal(err)
	}
	l, _ := a.List()
	if l[2].When != 100 || l[3].When != 100 || l[4] != (State{"5", true, 200}) || l[5].Earned {
		t.Error(l)
	}
	if a.Add(Local{filepath.Join(t.TempDir(), "none.json")}) != nil {
		t.Error("an empty list is not a problem")
	}
}
