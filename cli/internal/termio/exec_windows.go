//go:build windows

package termio

import (
	"os"
	"os/exec"
	"os/signal"
)

// Run starts Claude Code with this terminal and exits with its code; Windows can't replace a running process.
func Run(path string, args []string, env []string) error {
	code, err := Command(path, args, env)
	if err != nil {
		return err
	}
	os.Exit(code)
	return nil
}

// Command runs a program in front of the user and waits, returning its exit code.
func Command(path string, args []string, env []string) (int, error) {
	signal.Ignore(os.Interrupt) // Ctrl-C belongs to Claude Code, which shares the console
	defer signal.Reset(os.Interrupt)
	c := exec.Command(path, args...)
	c.Env, c.Stdin, c.Stdout, c.Stderr = env, os.Stdin, os.Stdout, os.Stderr
	err := c.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}
