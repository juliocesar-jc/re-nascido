//go:build !windows

package keeper

// Start does nothing here: the game only runs on Windows.
func Start(exe func() string) {}

// PastTitle cannot be told outside Windows.
func PastTitle(uint32) (past, known bool) { return false, false }

// SkipLogos does nothing here.
func SkipLogos(uint32) (string, bool) { return "", true }

// WatchScripts does nothing here.
func WatchScripts(exe func() string) (stop func()) { return func() {} }

// StartClock does nothing here.
func StartClock(exe func() string, want func() int) *Clock {
	return &Clock{want: want, done: make(chan struct{})}
}
