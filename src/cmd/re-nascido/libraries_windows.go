package main

import (
	"os"
	"syscall"

	"renascido/internal/achievements"
)

// The program is opened from wherever it was downloaded to, and Windows looks for libraries beside the program first: a
// file left there with the name of one would run with it. From here on only the system's folder counts. The copy that
// talks to Steam is left out: it loads Steam's own library by its whole path, and that one looks for more of Steam's.
func init() {
	if len(os.Args) > 1 && os.Args[1] == achievements.Argument {
		return
	}
	const system32, added = 0x800, 0x400
	if p := syscall.NewLazyDLL("kernel32.dll").NewProc("SetDefaultDllDirectories"); p.Find() == nil {
		p.Call(system32 | added)
	}
}
