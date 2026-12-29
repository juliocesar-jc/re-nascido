package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuietEmulator(t *testing.T) {
	for _, c := range [][2]string{
		{"[overlay::general]\nenable_experimental_overlay=1\nhook_delay_sec=5\n", "[overlay::general]\ndisable_achievement_notification=1\nenable_experimental_overlay=1\nhook_delay_sec=5\n"},
		{"# a\r\n[overlay::general]\r\nx=1\r\n", "# a\r\n[overlay::general]\r\ndisable_achievement_notification=1\r\nx=1\r\n"},
		{"[overlay::general]", "[overlay::general]\ndisable_achievement_notification=1\n"},
		{"[overlay::general]\ndisable_achievement_notification=0\n", ""},
		{"[other]\nx=1\n", ""},
	} {
		dir := t.TempDir()
		f := filepath.Join(dir, noticeFile)
		read := func() string { b, _ := os.ReadFile(f); return string(b) }
		os.WriteFile(f, []byte(c[0]), 0o644)
		want := c[1]
		if want == "" {
			want = c[0]
		}
		for range 2 {
			if err := QuietEmulator(dir); err != nil || read() != want {
				t.Errorf("%q: %q, %v", c[0], read(), err)
			}
		}
		if err := UnquietEmulator(dir); err != nil || read() != c[0] || exists(filepath.Join(dir, noticeCopy)) {
			t.Errorf("not as it was: %q, %v", read(), err)
		}
	}
	if dir := t.TempDir(); QuietEmulator(dir) != nil || UnquietEmulator(dir) != nil || exists(filepath.Join(dir, noticeFile)) {
		t.Error("made a file that was not there")
	}
}
