package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unicode/utf16"
)

func TestWriteShortcut(t *testing.T) {
	runtime.LockOSThread() // COM is started for one thread
	defer runtime.UnlockOSThread()
	if r, _, _ := pInit.Call(0, 2); int32(r) < 0 {
		t.Skip("no COM")
	}
	defer pUninit.Call()
	f := filepath.Join(t.TempDir(), "a.lnk")
	exe, _ := os.Executable()
	if err := writeShortcut(f, exe, exe); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	var name []byte
	for _, c := range utf16.Encode([]rune("RE:Nascido")) {
		name = append(name, byte(c), byte(c>>8))
	}
	if !bytes.Contains(b, name) || !bytes.Contains(b, []byte(filepath.Base(exe))) {
		t.Error("the shortcut does not have the name or the program")
	}
}
