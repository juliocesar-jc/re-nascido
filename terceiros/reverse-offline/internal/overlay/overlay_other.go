//go:build !windows

package overlay

// Overlay only exists on Windows.
type Overlay struct{}

func Start(Source) *Overlay      { return &Overlay{} }
func (*Overlay) Show() bool      { return false }
func (*Overlay) Problem() string { return "" }
