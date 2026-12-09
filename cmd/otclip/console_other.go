//go:build !windows

package main

// ownsConsole reports whether otclip has a console window of its own, which
// closes when it ends. Only Windows opens one for a program.
func ownsConsole() bool { return false }
