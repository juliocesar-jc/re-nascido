//go:build !windows

package panel

import "errors"

var errOS = errors.New("only on Windows")

func allowFirewall(string, int) error { return errOS }
func clearFirewall(string) error      { return errOS }
func firewallReady(string, int) bool  { return false }
func firewallRules() int              { return 0 }
func wideRules(string) int            { return 0 }
func firewallOn() bool                { return false }

func FirewallHelper([]string) int { return 1 }
