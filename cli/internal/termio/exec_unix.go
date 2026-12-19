//go:build !windows

package termio

import (
	"os"
	"syscall"
)

// Run puts Claude Code in this process's place, so it gets the terminal, signals and exit code as if run directly.
func Run(path string, args []string, env []string) error {
	FlushInput()
	return syscall.Exec(path, append([]string{"claude"}, args...), env)
}

// Command runs a program in front of the user and waits (a login), returning its exit code.
func Command(path string, args []string, env []string) (int, error) {
	p, err := os.StartProcess(path, append([]string{"claude"}, args...),
		&os.ProcAttr{Env: env, Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
	if err != nil {
		return -1, err
	}
	st, err := p.Wait()
	if err != nil {
		return -1, err
	}
	return st.ExitCode(), nil
}
