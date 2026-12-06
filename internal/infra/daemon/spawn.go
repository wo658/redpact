package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// Spawner returns a Spawn function that starts this executable's `serve`
// command detached from the terminal, logging to runtime.log in home.
func Spawner(home string) func() error {
	return func() error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(home, 0o700); err != nil {
			return err
		}
		log, err := os.OpenFile(filepath.Join(home, "runtime.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer log.Close()
		cmd := exec.Command(exe, "serve")
		cmd.Stdout = log
		cmd.Stderr = log
		// Hold no worktree open and leave the terminal's session, so
		// Ctrl-C in the agent's shell does not stop the runtime.
		cmd.Dir = "/"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
}
