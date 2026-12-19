package store

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// SyncNameLink keeps one link named after the account next to its folder (~/.claude-accounts/engineer-1 -> account-3),
// so its folder is easy to find; an empty name removes it. Same rule as the Mac app's syncNameLink.
// shortcut: no link on Windows, where making one needs developer mode or admin rights.
func SyncNameLink(id, name string) {
	if runtime.GOOS == "windows" {
		return
	}
	dir := AccountsDir()
	entries, _ := os.ReadDir(dir)
	var mine []string
	for _, e := range entries {
		if dest, err := os.Readlink(filepath.Join(dir, e.Name())); err == nil && dest == id {
			mine = append(mine, e.Name())
		}
	}
	want := Slug(name)
	if want != "" {
		base := want
		for n := 2; ; n++ {
			if contains(mine, want) {
				break
			}
			if _, err := os.Lstat(filepath.Join(dir, want)); err != nil {
				break
			}
			want = fmt.Sprintf("%s-%d", base, n) // taken by a folder or another account's link
		}
	}
	for _, old := range mine {
		if old != want {
			_ = os.Remove(filepath.Join(dir, old))
		}
	}
	if want != "" && !contains(mine, want) {
		_ = os.Symlink(id, filepath.Join(dir, want))
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
