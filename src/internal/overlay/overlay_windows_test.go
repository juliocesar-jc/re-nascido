package overlay

import "testing"

// Windows gives a program about 2000 callbacks, for good: looking for the game must not use one each time.
func TestOneCallback(t *testing.T) {
	window := eachWindow()
	for range 2500 {
		if eachWindow() != window {
			t.Fatal("a new callback each time")
		}
	}
	for range 5 {
		findGameWindow()
	}
}
