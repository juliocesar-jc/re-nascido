//go:build !windows

package main

import "reverse-offline/internal/panel"

func installSelf(int)                     {}
func removeFromWindows(int, *panel.Panel) {}
func leave(string, string)                {}
func finishRemove(string, string) int     { return 1 }
func remover() string                     { return "" }
func say(text string) string              { return text }

var spoken string
