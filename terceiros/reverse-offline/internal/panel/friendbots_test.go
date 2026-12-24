package panel

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFriendBots(t *testing.T) {
	for _, c := range []struct {
		on                  bool
		mode                string
		bots, friends, want int
	}{
		{false, "host", 5, 1, 0}, {true, "host", 5, 1, 4}, {true, "host", 5, 2, 3}, {true, "host", 2, 2, 2},
		{true, "host", 5, 5, 0}, {true, "joiner", 1, 1, 0},
	} {
		s := Settings{FriendBots: c.on, Mode: c.mode, Bots: c.bots, Friends: make([]Friend, c.friends)}
		if got := friendBots(s); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

// The choice is off until someone turns it on, and stays as chosen when the panel opens again.
func TestFriendBotsSaved(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "config"), 0o755)
	p := &Panel{Root: root}
	os.WriteFile(p.r().PanelSettings(), []byte(`{"mode":"host","bots":4}`), 0o644) // saved by an older version
	if p.load().FriendBots {
		t.Error("on by itself")
	}
	for _, v := range []bool{true, false} {
		p.apply(p.clean(map[string]any{"friend_bots": v})) // the settings are written before the bot template is needed
		if got := (&Panel{Root: root}).load(); got.FriendBots != v || got.Bots != 4 {
			t.Errorf("saved %v, read %+v", v, got)
		}
		if got := p.clean(map[string]any{"mode": "host"}); got.FriendBots != v {
			t.Errorf("a request without the setting changed it from %v", v)
		}
	}
}
