//go:build !devtools

package main

import (
	"fmt"
	"os"
)

// tools: the developer tools (and their only outside dependency) are left out of this build.
func tools([]string) {
	fmt.Fprintln(os.Stderr, "developer tools are not included in this build (go build -tags devtools)")
	os.Exit(2)
}
