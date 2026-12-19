// Package app is what claude does around the menu: choosing, the settings of claude --account,
// adding and deleting an account.
package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/rafaelcesartec/claude-switcher/cli/internal/identity"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/store"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/termio"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/tui"
)

const (
	orange = "\x1b[38;5;173m"
	green  = "\x1b[32m"
	dim    = "\x1b[2m"
	reset  = "\x1b[0m"
)

var out io.Writer = os.Stdout

func done(format string, a ...any) { fmt.Fprintf(out, green+"✓"+reset+" "+format+"\n", a...) }

// Banner is the line claude prints above Claude Code when it picked the account: "✳ Claude  Engineer 1 · Ultra".
func Banner(a store.Account, note string) {
	if note != "" {
		note = dim + "  ·  " + note + reset
	}
	fmt.Fprintf(out, "%s✳ Claude%s  %s%s\n", orange, reset, a.Label(), note)
}

// Refresh brings names and plans up to date from each account's Claude Code login, so the list shows who is
// signed in even with no Mac app around (Linux, Windows, a fresh install).
func Refresh(s store.State) store.State {
	type change struct{ id, name, plan string }
	var changes []change
	for _, p := range s.Profiles {
		if p.CLI != nil && p.Name == nil {
			continue // still waiting for its first login: the Mac app's to finish
		}
		id, ok := identity.Read(p.Dir(), store.Home())
		if !ok || id.Name == "" {
			continue
		}
		if p.Name == nil || *p.Name != id.Name || (id.Plan != "" && (p.Plan == nil || *p.Plan != id.Plan)) {
			changes = append(changes, change{p.ID, id.Name, id.Plan})
		}
	}
	if len(changes) == 0 {
		return s
	}
	n, err := store.Update(func(s *store.State) error {
		for _, c := range changes {
			for i := range s.Profiles {
				if s.Profiles[i].ID == c.id {
					s.Profiles[i].Name = store.Ptr(c.name)
					if c.plan != "" {
						s.Profiles[i].Plan = store.Ptr(c.plan)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return s
	}
	for _, c := range changes {
		if c.id != "main" {
			store.SyncNameLink(c.id, c.name)
		}
	}
	return n
}

// Choose is the menu claude shows when it asks. here is true when F was pressed: always this account in cwd.
func Choose(s store.State, cwd string) (a store.Account, here bool, ok bool) {
	s = Refresh(s)
	accounts := s.Accounts()
	items := make([]tui.Item, len(accounts))
	sel := 0
	for i, a := range accounts {
		items[i] = tui.Item{Label: a.Title, Detail: a.Plan}
		if a.Dir() == s.Default {
			sel = i
		}
	}
	r, ok, err := tui.Menu(tui.Options{
		Title: "choose an account", Items: items, Selected: sel,
		Keys: []tui.Key{{Key: "f", Hint: "F always in this folder"}},
	})
	if err != nil || !ok {
		return store.Account{}, false, false
	}
	return accounts[r.Index], r.Key == "f", true
}

// Setup is claude --account: the default account, this folder's account, adding and deleting accounts.
func Setup(s store.State, cwd string) error {
	s = Refresh(s)
	accounts := s.Accounts()
	folder, folderKey, mapped := s.FolderAccount(cwd)
	var items []tui.Item
	sel := len(accounts) // "Ask each time"
	for i, a := range accounts {
		tags := []string{}
		if a.Plan != "" {
			tags = append(tags, a.Plan)
		}
		if s.Fixed && a.Dir() == s.Default {
			tags = append(tags, "current")
			sel = i
		}
		if mapped && a.ID == folder.ID {
			tags = append(tags, "this folder")
		}
		items = append(items, tui.Item{Label: a.Title, Detail: strings.Join(tags, "  ·  ")})
	}
	ask := "choose when claude starts"
	if !s.Fixed {
		ask += "  ·  current"
	}
	items = append(items, tui.Item{Label: "Ask each time", Detail: ask})
	forget := -1
	if mapped {
		forget = len(items)
		items = append(items, tui.Item{Label: "Not in this folder", Detail: "stop opening " + folder.Title + " in " + store.ShortPath(folderKey)})
	}
	add := len(items)
	items = append(items, tui.Item{Label: "Add an account", Detail: "sign in to another Claude account"})
	isAccount := func(i int) bool { return i < len(accounts) }
	r, ok, err := tui.Menu(tui.Options{
		Title: "which account does claude open?", Items: items, Selected: sel,
		Keys: []tui.Key{
			{Key: "f", Hint: "F always in this folder", Allowed: isAccount},
			{Key: "d", Hint: "D delete", Allowed: func(i int) bool { return isAccount(i) && accounts[i].CLI != nil }},
		},
	})
	if err != nil || !ok {
		return err
	}
	switch {
	case isAccount(r.Index) && r.Key == "f":
		a := accounts[r.Index]
		if _, err := store.Update(func(s *store.State) error { s.SetFolder(cwd, a.ID); return nil }); err != nil {
			return err
		}
		done("claude opens %s in %s and the folders inside it.", a.Title, store.ShortPath(store.Canon(cwd)))
	case isAccount(r.Index) && r.Key == "d":
		return confirmDelete(accounts[r.Index])
	case isAccount(r.Index):
		a := accounts[r.Index]
		if _, err := store.Update(func(s *store.State) error { s.Default, s.Fixed = a.Dir(), true; return nil }); err != nil {
			return err
		}
		done("claude opens %s.%s", a.Title, overridden(mapped, folder, a))
	case r.Index == len(accounts):
		if _, err := store.Update(func(s *store.State) error { s.Fixed = false; return nil }); err != nil {
			return err
		}
		done("claude asks which account each time.%s", overridden(mapped, folder, store.Account{}))
	case r.Index == forget:
		if _, err := store.Update(func(s *store.State) error { delete(s.Folders, folderKey); return nil }); err != nil {
			return err
		}
		done("%s goes back to the default.", store.ShortPath(folderKey))
	case r.Index == add:
		return Add()
	}
	return nil
}

func overridden(mapped bool, folder, chosen store.Account) string {
	if !mapped || folder.ID == chosen.ID {
		return ""
	}
	return " Here it still opens " + folder.Title + ", this folder's account."
}

func confirmDelete(a store.Account) error {
	r, ok, err := tui.Menu(tui.Options{
		Title: "delete " + a.Title + " from this computer?",
		Items: []tui.Item{
			{Label: "Delete", Detail: "signs it out and moves its folders to the Trash"},
			{Label: "Cancel"},
		},
		Selected: 1,
	})
	if err != nil || !ok || r.Index != 0 {
		return err
	}
	if err := Delete(a.ID); err != nil {
		return err
	}
	done("%s was deleted.", a.Title)
	return nil
}

// Add signs in to a new account in a folder of its own, and lists it once the login is done.
// It never lists an account without a name: the Mac app would take that for a login that never finished.
func Add() error {
	claude, err := termio.Claude()
	if err != nil {
		return err
	}
	s, err := store.Load()
	if err != nil {
		return err
	}
	id, n := s.NextID()
	dir := filepath.Join(store.AccountsDir(), id)
	cli := filepath.Join(dir, "code")
	if err := os.MkdirAll(cli, 0o755); err != nil {
		return err
	}
	fmt.Fprintln(out, "Sign in with the account to add.")
	code, err := termio.Command(claude, []string{"auth", "login"}, termio.Env(cli))
	who, ok := identity.Read(cli, store.Home())
	if err != nil || code != 0 || !ok {
		_ = os.RemoveAll(dir)
		return errors.New("no account was signed in, so nothing was added")
	}
	for _, a := range s.Accounts() {
		if other, ok := identity.Read(a.Dir(), store.Home()); ok && other.Account == who.Account {
			logout(claude, cli)
			_ = os.RemoveAll(dir)
			return fmt.Errorf("that account is already on the list, as %s", a.Title)
		}
	}
	name := who.Name
	_, err = store.Update(func(s *store.State) error {
		s.Profiles = append(s.Profiles, store.Profile{
			ID: id, Color: store.Palette[(n-1)%len(store.Palette)],
			CLI: store.Ptr(cli), Desk: store.Ptr(filepath.Join(dir, "app")), // the Mac app opens this account's Claude from there
			Name: store.Ptr(name), Plan: optional(who.Plan),
		})
		return nil
	})
	if err != nil {
		return err
	}
	store.SyncNameLink(id, name)
	s, _ = store.Load()
	a, _ := s.ByID(id)
	done("Added %s. Open it with claude --account %s, or press F on it in a folder to always use it there.", a.Label(), a.Slug)
	return nil
}

// Delete signs the account out of Claude Code, takes it off the list and moves its folders to the Trash.
func Delete(id string) error {
	s, err := store.Load()
	if err != nil {
		return err
	}
	a, ok := s.ByID(id)
	if !ok {
		for _, p := range s.Profiles { // one still waiting for its login isn't listed, but can be deleted
			if p.ID == id {
				a, ok = store.Account{Profile: p, Title: id}, true
			}
		}
	}
	if !ok {
		return fmt.Errorf("no account %s", id)
	}
	if a.CLI == nil {
		return errors.New("the main account can't be deleted")
	}
	if a.Desk != nil && deskRunning(*a.Desk) {
		return fmt.Errorf("%s's Claude app is open: quit it first", a.Title)
	}
	if claude, err := termio.Claude(); err == nil {
		logout(claude, a.Dir())
	}
	if _, err := store.Update(func(s *store.State) error {
		var keep []store.Profile
		for _, p := range s.Profiles {
			if p.ID != id {
				keep = append(keep, p)
			}
		}
		s.Profiles = keep
		if s.Default == a.Dir() {
			s.Default = ""
		}
		for k, v := range s.Folders {
			if v == id {
				delete(s.Folders, k)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	store.SyncNameLink(id, "")
	label := a.Title
	for _, p := range []string{
		filepath.Join(store.AccountsDir(), id),
		filepath.Join(store.ConfigDir(), "photos", id),
		filepath.Join(store.ConfigDir(), "photos", id+"-claude"),
	} {
		if _, err := os.Lstat(p); err == nil {
			if err := trash(p, label); err != nil {
				return err
			}
		}
	}
	// a folder this account's login left outside ~/.claude-accounts
	if dir := a.Dir(); !strings.HasPrefix(dir, store.AccountsDir()+string(filepath.Separator)) {
		if _, err := os.Lstat(dir); err == nil {
			return trash(dir, label)
		}
	}
	return nil
}

func logout(claude, dir string) {
	c := exec.Command(claude, "auth", "logout")
	c.Env = termio.Env(dir)
	_ = c.Run()
}

// trash moves path to the Mac's Trash, elsewhere to ~/.claude-accounts/.trash, so nothing is lost for good.
func trash(path, label string) error {
	bin := filepath.Join(store.AccountsDir(), ".trash")
	if runtime.GOOS == "darwin" {
		bin = filepath.Join(store.Home(), ".Trash")
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(bin, filepath.Base(path)+" ("+label+")")
	if _, err := os.Lstat(dst); err == nil {
		dst += " " + time.Now().Format("2006-01-02 15.04.05")
	}
	return os.Rename(path, dst)
}

// deskRunning: on a Mac, this account's Claude app is open (it runs with --user-data-dir=<desk>).
func deskRunning(desk string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	return exec.Command("/usr/bin/pgrep", "-f", "--", "--user-data-dir="+desk).Run() == nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
