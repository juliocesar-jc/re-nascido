package tracker

import (
	"testing"
	"time"
)

// looks runs one look for each list of readings (the last of a list repeats) and returns the places believed.
func looks(names []string, readings ...[][3]float64) (out [][3]float64) {
	s := steady{}
	for i, r := range readings {
		n := 0
		p, _ := s.pos(1, names[min(i, len(names)-1)], func() ([3]float64, bool) {
			p := r[min(n, len(r)-1)]
			n++
			return p, true
		}, func(time.Duration) {})
		out = append(out, p)
	}
	return
}

func TestAPlaceForOneFrameIsNotBelieved(t *testing.T) {
	here, near, wall, other := [3]float64{1, 0, 1}, [3]float64{2, 0, 1}, [3]float64{-9, 0, 12}, [3]float64{14, 0, -3}
	one := []string{"a"}
	for name, c := range map[string]struct {
		names []string
		in    [][][3]float64
		want  [][3]float64
	}{
		"walks":                       {one, [][][3]float64{{here}, {near}}, [][3]float64{here, near}},
		"for a moment at a wall":      {one, [][][3]float64{{here}, {wall, wall, near}, {near}}, [][3]float64{here, near, near}},
		"between two walls":           {one, [][][3]float64{{here}, {wall}, {other}, {near}}, [][3]float64{here, here, here, near}},
		"really taken there":          {one, [][][3]float64{{here}, {wall}, {wall}, {wall}, {wall}}, [][3]float64{here, here, here, wall, wall}},
		"back and forth at a wall":    {one, [][][3]float64{{here}, {wall}, {wall}, {near}, {wall}, {wall}, {near}}, [][3]float64{here, here, here, near, near, near, near}},
		"born for a moment at a wall": {one, [][][3]float64{{wall, near, near}, {near}}, [][3]float64{near, near}},
		"a new body somewhere else":   {[]string{"a", "b"}, [][][3]float64{{here}, {wall}}, [][3]float64{here, wall}},
	} {
		got := looks(c.names, c.in...)
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("%s: %v, want %v", name, got, c.want)
				break
			}
		}
	}
}
