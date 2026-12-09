//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// ownsConsole reports whether otclip is the only program attached to its
// console window. That is so when Windows opened the window for it: a
// double-click in Explorer, a shortcut, the Run box. Started from a shell,
// the shell is attached too.
func ownsConsole() bool {
	var ids [2]uint32
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList").
		Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}
