//go:build !windows

package launcher

func Run(port int, title string, width, height int, onClose func()) {
	if onClose != nil {
		onClose()
	}
}

func Focus() bool { return false }

func Running() bool { return false }
