//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// ownConsole reports whether this program has a console window to itself,
// which is what happens when it's double-clicked in Explorer. When it's run
// from Command Prompt or PowerShell, the terminal shares the console too.
func ownConsole() bool {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	var ids [2]uint32
	n, _, _ := proc.Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	return n == 1
}
