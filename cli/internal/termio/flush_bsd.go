//go:build darwin || freebsd || netbsd || openbsd

package termio

import (
	"os"

	"golang.org/x/sys/unix"
)

// FlushInput drops keys and terminal replies still waiting after the menu, so none land in Claude Code's prompt.
func FlushInput() { _ = unix.IoctlSetPointerInt(int(os.Stdin.Fd()), unix.TIOCFLUSH, 1) } // 1 = FREAD: input only
