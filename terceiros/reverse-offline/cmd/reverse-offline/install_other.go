//go:build !windows

package main

import "reverse-offline/internal/panel"

func installSelf(int)                     {}
func removeFromWindows(int, *panel.Panel) {}
func leave(string, string)                {}
func finishRemove(string) int             { return 1 }
