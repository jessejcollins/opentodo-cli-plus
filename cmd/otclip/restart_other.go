//go:build !windows

package main

import (
	"os"
	"syscall"
)

// restart replaces this process with the program at exe, given the same
// arguments: the terminal goes straight to the new otclip.
func restart(exe string) error {
	return syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), os.Environ())
}
