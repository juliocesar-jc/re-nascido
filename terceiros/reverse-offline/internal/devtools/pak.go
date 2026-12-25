//go:build devtools

// Package devtools holds the offline developer tools (reverse-offline tools ...): the game archive reader,
// collision path finder, navigation grid builder and type database reader. Players never need them; their
// outputs live in data/.
package devtools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"reverse-offline/internal/pak"
)

type (
	Entry = pak.Entry
	Pak   = pak.Pak
)

// OpenPak opens the archive.
func OpenPak(path string) (*Pak, error) { return pak.Open(path) }

// GameDir is the default install folder of Resident Evil Re:Verse.
func GameDir() string {
	if runtime.GOOS == "windows" {
		return `C:\Program Files (x86)\Steam\steamapps\common\Resident Evil ReVerse`
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "Steam", "steamapps", "common", "Resident Evil ReVerse")
}

// Magics groups all entries by their first 4 bytes.
func Magics(p *Pak, w io.Writer) {
	counts := map[string]int{}
	ex := map[string]Entry{}
	head := map[string][]byte{}
	for _, e := range p.Entries {
		h, err := p.Read(e, 16)
		key := "ERR"
		if err == nil && len(h) >= 4 {
			key = string(h[:4])
		}
		counts[key]++
		if _, ok := ex[key]; !ok {
			ex[key], head[key] = e, h
		}
	}
	type kv struct {
		k string
		n int
	}
	var list []kv
	for k, n := range counts {
		list = append(list, kv{k, n})
	}
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			if list[j].n > list[i].n {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
	for _, x := range list {
		fmt.Fprintf(w, "%6d  %-14q %x  size=%d\n", x.n, x.k, head[x.k], ex[x.k].Size)
	}
}

// Dump extracts every entry whose content starts with magic (a prefix of the first 4 bytes) to dir as <hash_lower>_<hash_upper>.<ext>.
func Dump(p *Pak, magic, dir, ext string) (int, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	n := 0
	for _, e := range p.Entries {
		h, err := p.Read(e, 4)
		if err != nil || !strings.HasPrefix(string(h), magic) { // a prefix, so "USR" matches "USR\x00"
			continue
		}
		data, err := p.Read(e, 0)
		if err != nil {
			return n, err
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%08x_%08x.%s", e.HashLower, e.HashUpper, ext)), data, 0o644); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
