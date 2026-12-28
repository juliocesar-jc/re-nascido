package bots

import "testing"

// The host's side of RemotePlayer.receive: which candidates survive, and whether the window is read as a delta.
func TestBaseTimestamp(t *testing.T) {
	var queue []uint64
	var win []uint64
	for k := 0; k < 80*300; k++ {
		if win = append(win, uint64(float64(k)*1000/80)+20); len(win) > 5 {
			win = win[1:]
		}
		base := uint64(baseTimestamp(win[0]))
		for len(queue) > 0 && base > queue[0] {
			queue = queue[1:]
		}
		if len(queue) > 0 && queue[0] == base {
			t.Fatalf("command %d: the host would read a full window as a delta", k)
		}
		if queue = append(queue, win[0]); len(queue) > 5 {
			t.Fatalf("command %d: the host keeps %d commands", k, len(queue))
		}
	}
}
