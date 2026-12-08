package proc

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
)

// ErrNoFileManager means this system has no known way to show a folder.
var ErrNoFileManager = errors.New("no file manager is known for this system")

// Reveal shows a folder in the system's file manager. It waits only until
// the file manager was asked, not until its window closes.
func Reveal(ctx context.Context, dir string) error {
	name, args, ok := revealCommand(runtime.GOOS, dir)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNoFileManager, runtime.GOOS)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	if runtime.GOOS == "windows" {
		// explorer exits 1 even when it opened the folder.
		_ = cmd.Run()
		return nil
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, dir, err, out)
	}
	return nil
}

// revealCommand is the program that shows dir in the file manager of goos.
// dir is passed as one argument after any options, never through a shell.
func revealCommand(goos, dir string) (name string, args []string, ok bool) {
	switch goos {
	case "darwin":
		return "open", []string{"--", dir}, true
	case "linux", "freebsd", "openbsd", "netbsd":
		return "xdg-open", []string{dir}, true
	case "windows":
		return "explorer", []string{dir}, true
	}
	return "", nil, false
}
