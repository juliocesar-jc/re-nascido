//go:build !windows

package sfx

// Play does nothing outside Windows.
func Play(ID, int) {}

// Use does nothing where nothing plays.
func Use(map[ID][]int16) {}
