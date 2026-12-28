//go:build !windows

package overlay

// Overlay only exists on Windows.
type Overlay struct{}

// ShowGame only exists on Windows.
func ShowGame() {}

func (*Overlay) ShowWon(Won) bool { return false }

func Start(Source) *Overlay      { return &Overlay{} }
func (*Overlay) Show() bool      { return false }
func (*Overlay) Problem() string { return "" }

// SetGameExe has no effect without the Windows overlay.
func SetGameExe(string) {}
