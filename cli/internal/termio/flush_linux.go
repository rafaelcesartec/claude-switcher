//go:build linux

package termio

import (
	"os"

	"golang.org/x/sys/unix"
)

// FlushInput drops keys and terminal replies still waiting after the menu, so none land in Claude Code's prompt.
func FlushInput() { _ = unix.IoctlSetInt(int(os.Stdin.Fd()), unix.TCFLSH, unix.TCIFLUSH) }
