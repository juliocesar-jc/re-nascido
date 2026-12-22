//go:build !windows

package panel

import "errors"

func elevate(string) error { return errors.New("only on Windows") }
