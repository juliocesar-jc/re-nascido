//go:build !windows

package achievements

import (
	"errors"
	"io"
)

const Argument = "achievements"

type Steam struct{ Exe, Dir string }

var errWindows = errors.New("a Steam não respondeu")

func (Steam) List() ([]State, error)               { return nil, errWindows }
func (Steam) Set(map[string]bool) ([]State, error) { return nil, errWindows }
func Helper([]string, io.Writer) int               { return 1 }
