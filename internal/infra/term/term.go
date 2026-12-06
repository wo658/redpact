// Package term reads a value from standard input without showing it.
package term

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ReadSecret reads one value from in. On a terminal it writes text to
// prompt, turns echo off with stty and reads one line; otherwise it reads
// everything, so a value can come from a file or another program. One
// trailing newline is dropped either way.
func ReadSecret(in *os.File, prompt io.Writer, text string) (string, error) {
	if !isTerminal(in) {
		data, err := io.ReadAll(in)
		if err != nil {
			return "", err
		}
		return trimNewline(string(data)), nil
	}
	_, _ = io.WriteString(prompt, text)
	// Best effort: without stty the value is read with echo on.
	if err := stty(in, "-echo"); err == nil {
		defer func() {
			_ = stty(in, "echo")
			_, _ = io.WriteString(prompt, "\n")
		}()
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return trimNewline(line), nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func stty(in *os.File, arg string) error {
	cmd := exec.Command("stty", arg)
	cmd.Stdin = in
	return cmd.Run()
}

func trimNewline(s string) string {
	s = strings.TrimSuffix(s, "\n")
	return strings.TrimSuffix(s, "\r")
}
