package store

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// VS Code's Claude Code extension lists a folder's conversations from the main account's ~/.claude/projects, even
// when its chat runs in another account through claude-switcher. ShareHistory makes the main account's folder for
// cwd a link to that account's, so the list shows the conversations of the account that folder opens.

var nonAlnum = regexp.MustCompile(`[^a-zA-Z0-9]`)

// projectName is Claude Code's name for a folder's conversations: every character but letters and digits becomes -.
// shortcut: Claude Code shortens names past 200 characters with a hash of its own; those folders are left alone.
func projectName(cwd string) (string, bool) {
	n := nonAlnum.ReplaceAllString(cwd, "-")
	return n, len(n) <= 200
}

// ShareHistory links the main account's conversations folder for cwd to accountDir's, moving the conversations
// already there into the account's; what both have (each account's memory of the folder) waits beside it, in
// <name>.main-account. accountDir "" takes the link away again and puts that back. Best effort: Claude Code
// starts whatever happens here.
func ShareHistory(cwd, accountDir string) error {
	name, ok := projectName(Canon(cwd))
	if !ok {
		return nil
	}
	main := filepath.Join(Home(), ".claude", "projects", name)
	aside := main + ".main-account"
	cur, linkErr := os.Readlink(main)
	ours := linkErr == nil && strings.HasPrefix(cur, AccountsDir()+string(filepath.Separator))
	if accountDir == "" {
		if !ours {
			return nil
		}
		if err := os.Remove(main); err != nil {
			return err
		}
		if _, err := os.Lstat(aside); err == nil {
			return os.Rename(aside, main)
		}
		return nil
	}
	want := filepath.Join(accountDir, "projects", name)
	if linkErr == nil && cur == want {
		return nil
	}
	if err := os.MkdirAll(want, 0o700); err != nil {
		return err
	}
	if linkErr == nil {
		if !ours {
			return nil // a link someone else made
		}
		if err := os.Remove(main); err != nil {
			return err
		}
	} else if err := moveInto(main, want); err != nil {
		return err
	} else if _, err := os.Lstat(main); err == nil {
		if _, err := os.Lstat(aside); err == nil {
			return nil // one is waiting there already: leave both for a person to sort out
		}
		if err := os.Rename(main, aside); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(main), 0o700); err != nil {
		return err
	}
	return os.Symlink(want, main)
}

// moveInto moves every entry of src into dst but the names dst has already, and removes src if that empties it.
func moveInto(src, dst string) error {
	entries, err := os.ReadDir(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		to := filepath.Join(dst, e.Name())
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		if err := os.Rename(filepath.Join(src, e.Name()), to); err != nil {
			return err
		}
	}
	if left, _ := os.ReadDir(src); len(left) == 0 {
		return os.Remove(src)
	}
	return nil
}
