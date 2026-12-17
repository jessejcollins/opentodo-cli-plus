package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/update"
)

// canSelfUpdate reports whether otclip can replace itself with a release:
// there is one for this system, and this isn't a `go run` build.
func canSelfUpdate() bool {
	if !update.Supported(runtime.GOOS, runtime.GOARCH) {
		return false
	}
	exe, err := update.Executable()
	return err == nil && !strings.Contains(exe, "go-build")
}

// installUpdate downloads release v, checks it and puts it in place of the
// running program.
func installUpdate(v string) error {
	exe, err := update.Executable()
	if err != nil {
		return fmt.Errorf("can't find otclip's own program: %w", err)
	}
	fmt.Printf("Downloading otclip %s…\n", v)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	err = update.Installer{UserAgent: userAgent()}.Install(ctx, v, exe)
	if err != nil {
		return fmt.Errorf("updating to %s: %w\nYou can download it from %s", v, err, update.DownloadURL)
	}
	fmt.Printf("otclip is now %s. Your settings and encryption key are kept.\n", v)
	return nil
}

// updateAndRestart installs v, chosen in the task list, and starts the new
// otclip in its place, with the same arguments.
func updateAndRestart(v string) error {
	if err := installUpdate(v); err != nil {
		return err
	}
	exe, err := update.Executable()
	if err != nil {
		return err
	}
	fmt.Println("Restarting…")
	return restart(exe)
}

// runUpdate is `otclip update`: it looks for a newer release and, when the
// user says yes (or passed --yes), installs it. It asks GitHub even when
// update_check is off: the user asked.
func runUpdate(args []string) error {
	yes := false
	for _, a := range args {
		switch a {
		case "-y", "--yes", "-yes":
			yes = true
		default:
			return fmt.Errorf("unknown argument %q (usage: otclip update [--yes])", a)
		}
	}
	if !canSelfUpdate() {
		return fmt.Errorf("this otclip can't update itself: download the new release from %s, or build it from source", update.DownloadURL)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	newer, err := update.Checker{UserAgent: userAgent()}.Newer(ctx, version)
	if err != nil {
		return fmt.Errorf("checking for an update: %w", err)
	}
	if newer == "" {
		fmt.Printf("otclip %s is up to date.\n", version)
		return nil
	}
	fmt.Printf("otclip %s is available (this is %s).\n", newer, version)
	if !yes {
		if a := strings.ToLower(prompt(stdin, "Update now? (y/n)", "y", "")); a != "y" && a != "yes" {
			return errors.New("not updated")
		}
	}
	return installUpdate(newer)
}
