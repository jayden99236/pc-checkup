//go:build !windows

package main

// ownConsole only matters on Windows, where double-clicking opens a console.
func ownConsole() bool { return false }
