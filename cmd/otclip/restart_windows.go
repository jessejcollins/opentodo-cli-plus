//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
)

// restart runs the program at exe, given the same arguments, in this
// console, and ends with its exit code: Windows can't replace a running
// process with another.
func restart(exe string) error {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
	return err
}
