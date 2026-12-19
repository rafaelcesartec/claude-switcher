package store

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Account is a profile as the terminal shows it: its number in the list, its short name and its title.
type Account struct {
	Profile
	N     int    // 1-based position in the list
	Slug  string // "Engineer 1" -> "engineer-1", what claude --account takes
	Title string // the name, or "Claude account" before one is known
	Plan  string
}

// Label is "Engineer 1 · Ultra", or just the title with no plan.
func (a Account) Label() string {
	if a.Plan == "" {
		return a.Title
	}
	return a.Title + " · " + a.Plan
}

// Slug is the same short name the Mac app gives a folder: accents dropped, lowercase, words joined by dashes.
// "" when nothing usable is left.
func Slug(name string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(name) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	words := strings.FieldsFunc(strings.ToLower(b.String()), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r))
	})
	return strings.Join(words, "-")
}

// Accounts lists the accounts done with their login, numbered, each with a short name of its own
// (a repeated one gets -2, -3…), the same way the Mac app's list always did.
func (s State) Accounts() []Account {
	var out []Account
	used := map[string]bool{}
	for _, p := range s.Profiles {
		if !p.Ready() {
			continue
		}
		a := Account{Profile: p, N: len(out) + 1, Title: deref(p.Name), Plan: deref(p.Plan)}
		if a.Title == "" {
			a.Title = "Claude account"
		}
		base := Slug(a.Title)
		if base == "" {
			base = "account-" + strconv.Itoa(a.N)
		}
		a.Slug = base
		for n := 2; used[a.Slug]; n++ {
			a.Slug = fmt.Sprintf("%s-%d", base, n)
		}
		used[a.Slug] = true
		out = append(out, a)
	}
	return out
}

// Find takes an account's number in the list or its short name.
func (s State) Find(arg string) (Account, bool) {
	for _, a := range s.Accounts() {
		if arg == strconv.Itoa(a.N) || arg == a.Slug {
			return a, true
		}
	}
	return Account{}, false
}

func (s State) ByID(id string) (Account, bool) {
	for _, a := range s.Accounts() {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

// DefaultAccount is the account whose folder active-cli names.
func (s State) DefaultAccount() (Account, bool) {
	for _, a := range s.Accounts() {
		if a.Dir() == s.Default {
			return a, true
		}
	}
	return Account{}, false
}

// Canon is the folder as it is saved in folders.json: absolute, with symlinks resolved.
func Canon(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	return filepath.Clean(dir)
}

// samePath: Mac and Windows file systems usually ignore case.
func samePath(a, b string) bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// FolderAccount is the account set for dir or the nearest folder above it, and that folder.
func (s State) FolderAccount(dir string) (Account, string, bool) {
	for d := Canon(dir); ; {
		for k, id := range s.Folders {
			if samePath(k, d) {
				if a, ok := s.ByID(id); ok {
					return a, k, true
				}
			}
		}
		up := filepath.Dir(d)
		if up == d {
			return Account{}, "", false
		}
		d = up
	}
}

// SetFolder makes claude open this account in dir and the folders below it.
func (s *State) SetFolder(dir, id string) {
	dir = Canon(dir)
	for k := range s.Folders {
		if samePath(k, dir) {
			delete(s.Folders, k)
		}
	}
	s.Folders[dir] = id
}

// ClearFolder removes dir's own account; a folder above it may still have one.
func (s *State) ClearFolder(dir string) {
	dir = Canon(dir)
	for k := range s.Folders {
		if samePath(k, dir) {
			delete(s.Folders, k)
		}
	}
}

// NextID is the first account-N (N >= 2) that neither the list nor a folder on disk uses.
func (s State) NextID() (string, int) {
	for n := 2; ; n++ {
		id := "account-" + strconv.Itoa(n)
		taken := false
		for _, p := range s.Profiles {
			taken = taken || p.ID == id
		}
		if _, err := os.Lstat(filepath.Join(AccountsDir(), id)); err == nil {
			taken = true
		}
		if !taken {
			return id, n
		}
	}
}

// ShortPath shows a folder with ~ for the home folder.
func ShortPath(dir string) string {
	h := Home()
	if dir == h {
		return "~"
	}
	if rest, ok := strings.CutPrefix(dir, h+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return dir
}
