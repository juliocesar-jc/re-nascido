//go:build !windows

package setup

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Supported: one-click setup exists on this OS. Elsewhere the game is pointed at the server with a Steam launch option.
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

var errOS = errors.New("not available on this OS")

func launchSteam(string) error { return errOS }

func ForgetInstaller()                                                  {}
func ProgramDir() string                                                { return "" }
func InstalledVersion() string                                          { return "" }
func InstalledBuild() string                                            { return "" }
func InstallSelf(string, string, string, time.Duration) (string, error) { return "", errOS }
func ForgetSelf(string)                                                 {}
func Open(string, ...string) error                                      { return errOS }
func SteamOpen() bool                                                   { return false }
func CloseSteam() (func(), error)                                       { return nil, errOS }
func SteamName() string                                                 { return "" }
func Places() []string                                                  { return nil }
