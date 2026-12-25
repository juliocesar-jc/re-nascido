//go:build !windows

package setup

import (
	"errors"
	"os"
	"path/filepath"
)

// Supported: one-click setup exists on this OS. Linux uses scripts/linux and a Steam launch option.
const Supported = false

func steamDir() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "Steam")
}

func steamAccount() uint32 { return 0 }

func shortcutFiles() []string { return nil }

func createShortcuts(exe, icon string) ([]string, error) {
	return nil, errors.New("not available on this OS")
}

func installerExe() string { return "" }

// PickFolder is Windows only.
func PickFolder(title string) (string, error) { return "", errors.New("not available on this OS") }

// LaunchGame is Windows only.
func LaunchGame(port int) error { return errors.New("not available on this OS") }
