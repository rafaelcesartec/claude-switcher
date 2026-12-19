//go:build windows

package termio

// FlushInput: the Windows console keeps no terminal replies to drop.
func FlushInput() {}
