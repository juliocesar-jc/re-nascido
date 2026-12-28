//go:build !windows

package keeper

// Start does nothing here: the game only runs on Windows.
func Start(exe func() string) {}

// PastTitle cannot be told outside Windows.
func PastTitle(uint32) (past, known bool) { return false, false }

// SkipLogos does nothing here.
func SkipLogos(uint32) (string, bool) { return "", true }
