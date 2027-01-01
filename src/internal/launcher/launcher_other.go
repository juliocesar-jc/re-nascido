//go:build !windows

package launcher

import "errors"

func Run(Host) error { return errors.New("the launcher only exists on Windows; use --no-window") }

func Focus() bool { return false }

func LetFront() {}

func Alert(string) {}

// Notice does nothing here.
func Notice(string) {}

func systemLanguage() string { return "pt" }

func Page(string) {}

func Quit() {}
