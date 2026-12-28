//go:build !windows

package keeper

// Start does nothing here: the game only runs on Windows.
func Start(exe func() string) {}
