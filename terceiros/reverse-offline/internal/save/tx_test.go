package save

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestWriteConcurrentAndAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data00-1.bin")
	a, b := bytes.Repeat([]byte("a"), 8192), bytes.Repeat([]byte("b"), 8192)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(v []byte) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if err := Write(path, v); err != nil {
					t.Errorf("Write: %v", err)
				}
			}
		}(map[bool][]byte{true: a, false: b}[i%2 == 0])
	}
	for i := 0; i < 200; i++ {
		got, err := os.ReadFile(path)
		if err == nil && !bytes.Equal(got, a) && !bytes.Equal(got, b) {
			t.Fatalf("read a partial file: %d bytes", len(got))
		}
	}
	wg.Wait()
	left, _ := filepath.Glob(filepath.Join(dir, ".*.novo-*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestSetClearedFailureLeavesBody(t *testing.T) {
	s := recordSave(false, true, false)
	before := bytes.Clone(s.body)
	if _, err := s.SetCleared(map[int]bool{1: true, 99: true}); err == nil {
		t.Fatal("accepted an achievement out of range")
	}
	if !bytes.Equal(before, s.body) {
		t.Fatal("failed SetCleared mutated the save body")
	}
}
