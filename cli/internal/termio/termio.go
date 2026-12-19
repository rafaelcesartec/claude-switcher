// Package termio finds the real Claude Code program and hands the terminal over to it.
package termio

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/term"
)

// TTY: a person at the keyboard, the only case where claude may ask.
func TTY() bool { return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) }

// Claude is the real claude program on PATH, never this one (the shell's claude is only a function calling us).
func Claude() (string, error) {
	self, _ := os.Executable()
	self, _ = filepath.EvalSymlinks(self)
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		p, err := exec.LookPath(filepath.Join(dir, "claude"))
		if err != nil {
			continue
		}
		if real, _ := filepath.EvalSymlinks(p); real == self {
			continue
		}
		return p, nil
	}
	return "", errors.New("Claude Code isn't installed: no claude program on PATH")
}

// Env is this environment with CLAUDE_CONFIG_DIR set to dir; "" (the main account) leaves it as it was.
func Env(dir string) []string {
	env := os.Environ()
	if dir == "" {
		return env
	}
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") {
			out = append(out, kv)
		}
	}
	return append(out, "CLAUDE_CONFIG_DIR="+dir)
}
