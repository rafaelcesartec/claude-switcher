// Package store reads and changes the account list the Claude Switcher keeps in ~/.config/claude-accounts.
// The Mac app (Swift) and this program share these files, so every change is one locked read-modify-write.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Profile is one account, as profiles.json saves it. A nil CLI is the main account (Claude Code's own ~/.claude);
// a CLI with no Name is an account still waiting for its first login, left out of the terminal's list.
type Profile struct {
	CLI   *string `json:"cli,omitempty"`
	Color string  `json:"color"`
	Desk  *string `json:"desk,omitempty"`
	ID    string  `json:"id"`
	Name  *string `json:"name,omitempty"`
	Plan  *string `json:"plan,omitempty"`
}

// Dir is the account's Claude Code folder (CLAUDE_CONFIG_DIR), "" for the main account.
func (p Profile) Dir() string { return deref(p.CLI) }

func (p Profile) Ready() bool { return p.CLI == nil || p.Name != nil }

type list struct {
	Profiles []Profile `json:"profiles"`
	Version  int       `json:"version"`
}

// State is everything the terminal needs: the accounts, the default and the folders with an account of their own.
type State struct {
	Profiles []Profile
	// Default is the Claude Code folder the default account uses ("" = main), from active-cli.
	Default string
	// Fixed: claude opens the default straight away; otherwise it asks each time (the fixed file).
	Fixed bool
	// Folders maps a folder (absolute, symlinks resolved) to the id of the account claude opens in it and below.
	Folders map[string]string
}

var Palette = []string{"#D97757", "#4F7DD9", "#3E9B6E", "#9466E0", "#C9558A", "#B08A3E"}

// Home is the user's home folder; tests point HOME (USERPROFILE on Windows) elsewhere.
func Home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

func ConfigDir() string   { return filepath.Join(Home(), ".config", "claude-accounts") }
func AccountsDir() string { return filepath.Join(Home(), ".claude-accounts") }

func path(name string) string { return filepath.Join(ConfigDir(), name) }

// ErrBroken: profiles.json doesn't read. It is left as it is: the Mac app moves it aside, nobody overwrites it.
var ErrBroken = errors.New("the account list (profiles.json) doesn't read")

// Load reads the state without locking. With no list yet there is only the main account.
func Load() (State, error) {
	s := State{Folders: map[string]string{}}
	b, err := os.ReadFile(path("profiles.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.Profiles = []Profile{{ID: "main", Color: Palette[0]}}
	case err != nil:
		return s, err
	default:
		var l list
		if err := json.Unmarshal(b, &l); err != nil || len(l.Profiles) == 0 {
			return s, fmt.Errorf("%w: %v", ErrBroken, err)
		}
		s.Profiles = l.Profiles
	}
	if b, err := os.ReadFile(path("active-cli")); err == nil {
		s.Default = strings.TrimSpace(string(b))
	}
	_, err = os.Stat(path("fixed"))
	s.Fixed = err == nil
	if b, err := os.ReadFile(path("folders.json")); err == nil {
		_ = json.Unmarshal(b, &s.Folders) // a broken one just means no folder has an account
	}
	return s, nil
}

// Update runs change on the current state under the lock and saves whatever it changed.
func Update(change func(*State) error) (State, error) {
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		return State{}, err
	}
	unlock, err := lock(path(".lock"))
	if err != nil {
		return State{}, err
	}
	defer unlock()
	old, err := Load()
	if err != nil {
		return old, err
	}
	s := old
	s.Profiles = append([]Profile(nil), old.Profiles...)
	s.Folders = make(map[string]string, len(old.Folders))
	for k, v := range old.Folders {
		s.Folders[k] = v
	}
	if err := change(&s); err != nil {
		return old, err
	}
	return s, save(old, s)
}

func save(old, s State) error {
	b, err := json.MarshalIndent(list{Profiles: s.Profiles, Version: 2}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeIfChanged("profiles.json", append(b, '\n')); err != nil {
		return err
	}
	if s.Default != old.Default {
		if err := writeAtomic(path("active-cli"), []byte(s.Default)); err != nil {
			return err
		}
	}
	if s.Fixed != old.Fixed {
		if s.Fixed {
			if err := writeAtomic(path("fixed"), nil); err != nil {
				return err
			}
		} else if err := os.Remove(path("fixed")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if len(s.Folders) == 0 && len(old.Folders) == 0 {
		return nil
	}
	f, err := json.MarshalIndent(s.Folders, "", "  ")
	if err != nil {
		return err
	}
	return writeIfChanged("folders.json", append(f, '\n'))
}

func writeIfChanged(name string, b []byte) error {
	if cur, err := os.ReadFile(path(name)); err == nil && string(cur) == string(b) {
		return nil
	}
	return writeAtomic(path(name), b)
}

// writeAtomic writes next to the file and renames it over, so a reader never sees half a file.
func writeAtomic(dst string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func Ptr(s string) *string { return &s }
