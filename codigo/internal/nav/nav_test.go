package nav

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRejectsBadCell(t *testing.T) {
	for _, cell := range []string{"0", "-1"} {
		p := filepath.Join(t.TempDir(), "map.json")
		os.WriteFile(p, []byte(`{"name":"x","cell":`+cell+`,"floors":{}}`), 0o644)
		if _, err := load(p); err == nil {
			t.Errorf("accepted cell %s", cell)
		}
	}
}

func TestSpotsBadCellDoesNotPanic(t *testing.T) {
	m := &Map{cell: -1, floors: map[cellKey][]float64{}}
	if s := m.Spots(Vec{}, 1, 5, nil, 3); len(s) != 0 {
		t.Fatal("returned spots with a negative cell")
	}
}
