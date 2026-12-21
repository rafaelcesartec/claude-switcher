package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/rafaelcesartec/claude-switcher/cli/internal/quota"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/shell"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/store"
)

// self is how the shell should call this program: by the name on PATH when that is this program (a Homebrew
// link keeps working across upgrades), else by where it is.
func self() string {
	exe, err := os.Executable()
	if err != nil {
		return "claude-switcher"
	}
	real, _ := filepath.EvalSymlinks(exe)
	if p, err := exec.LookPath("claude-switcher"); err == nil {
		if r, _ := filepath.EvalSymlinks(p); r == real {
			if abs, err := filepath.Abs(p); err == nil {
				return abs
			}
		}
	}
	return exe
}

func install(args []string) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	update := fs.Bool("update", false, "only rewrite what is there already")
	bin := fs.String("bin", "", "the program the shells and editors call (default: this one)")
	copySelf := fs.Bool("copy", false, "copy this program to "+store.ShortPath(installedBin())+" and use that copy (what the Mac app does)")
	quiet := fs.Bool("quiet", false, "print nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	home := store.Home()
	if *update && !shell.Installed(home) {
		return nil
	}
	switch {
	case *copySelf:
		if err := copyTo(installedBin()); err != nil {
			return err
		}
		*bin = installedBin()
	case *bin == "":
		*bin = self()
	}
	changed, err := shell.Install(home, *bin, *update)
	editors, kept, eerr := shell.InstallEditors(home, *bin, *update)
	if !*quiet {
		if len(changed) > 0 {
			fmt.Printf("claude now goes through Claude Switcher in %s. Open a new terminal to use it.\n", strings.Join(changed, ", "))
		}
		if len(editors) > 0 {
			fmt.Printf("Claude Code's chat in %s now opens this folder's account. Reload its window to use it.\n", strings.Join(editors, ", "))
		}
		for _, k := range kept {
			fmt.Printf("%s already starts Claude Code through another program (claudeCode.claudeProcessWrapper), so it's left as it is.\n", k)
		}
		if len(changed)+len(editors) == 0 && err == nil && eerr == nil {
			fmt.Println("Nothing to change: claude already goes through Claude Switcher.")
		}
	}
	return errors.Join(err, eerr)
}

// installedBin is where --copy puts this program: a place of its own that stays when the Mac app goes.
func installedBin() string {
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(store.Home(), "AppData", "Local")
		}
		return filepath.Join(base, "Programs", "claude-switcher", "claude-switcher.exe")
	}
	return filepath.Join(store.Home(), ".local", "bin", "claude-switcher")
}

// copyTo puts this program at dst, unless the same one is there; the old one goes by a rename, so a claude
// that is running from it keeps running.
func copyTo(dst string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	src, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if cur, err := os.ReadFile(dst); err == nil && bytes.Equal(cur, src) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".new"
	if err := os.WriteFile(tmp, src, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func uninstall() error {
	changed, err := shell.Uninstall(store.Home())
	editors, eerr := shell.UninstallEditors(store.Home())
	if len(changed) > 0 {
		fmt.Printf("claude is plain Claude Code again in %s (from the next terminal). Your accounts stay in %s.\n",
			strings.Join(changed, ", "), store.AccountsDir())
	}
	if len(editors) > 0 {
		fmt.Printf("Claude Code's chat in %s opens the main account again, from its next window.\n", strings.Join(editors, ", "))
	}
	if len(changed)+len(editors) == 0 && err == nil && eerr == nil {
		fmt.Println("Nothing to change: no shell or editor had Claude Switcher's lines.")
	}
	return errors.Join(err, eerr)
}

// profiles is for the Mac app: each change is one locked read-modify-write, and every answer is the whole state
// as JSON, which the app reloads instead of keeping a copy it would later write over the terminal's changes.
//
//	profiles list
//	profiles add --id ID --color C --cli DIR --desk DIR   (an account waiting for its login)
//	profiles set --id ID --name N [--plan P]
//	profiles remove --id ID                              (its folders are the caller's to delete)
//	profiles default --id ID | --ask
func profiles(args []string) (int, error) {
	if len(args) == 0 {
		return 2, errors.New("profiles: list, add, set, remove or default")
	}
	fs := flag.NewFlagSet("profiles "+args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	id := fs.String("id", "", "")
	color := fs.String("color", "", "")
	cli := fs.String("cli", "", "")
	desk := fs.String("desk", "", "")
	name := fs.String("name", "", "")
	plan := fs.String("plan", "", "")
	ask := fs.Bool("ask", false, "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2, err
	}
	need := func() error {
		if *id == "" {
			return errors.New("profiles " + args[0] + ": --id is missing")
		}
		return nil
	}
	var s store.State
	var err error
	switch args[0] {
	case "list":
		s, err = store.Load()
	case "add":
		if err = need(); err == nil {
			s, err = store.Update(func(s *store.State) error {
				for _, p := range s.Profiles {
					if p.ID == *id {
						return fmt.Errorf("there is already an account %s", *id)
					}
				}
				s.Profiles = append(s.Profiles, store.Profile{ID: *id, Color: *color, CLI: opt(*cli), Desk: opt(*desk)})
				return nil
			})
		}
	case "set":
		if err = need(); err == nil {
			s, err = store.Update(func(s *store.State) error {
				for i := range s.Profiles {
					if s.Profiles[i].ID == *id {
						s.Profiles[i].Name, s.Profiles[i].Plan = opt(*name), opt(*plan)
						return nil
					}
				}
				return fmt.Errorf("no account %s", *id)
			})
		}
	case "remove":
		if err = need(); err == nil {
			s, err = store.Update(func(s *store.State) error {
				var keep []store.Profile
				for _, p := range s.Profiles {
					if p.ID == *id && p.CLI == nil {
						return errors.New("the main account can't be removed")
					}
					if p.ID != *id {
						keep = append(keep, p)
					} else if s.Default == p.Dir() {
						s.Default = ""
					}
				}
				s.Profiles = keep
				for k, v := range s.Folders {
					if v == *id {
						delete(s.Folders, k)
					}
				}
				return nil
			})
		}
	case "default":
		s, err = store.Update(func(s *store.State) error {
			if *ask {
				s.Fixed = false
				return nil
			}
			for _, p := range s.Profiles {
				if p.ID == *id {
					s.Default, s.Fixed = p.Dir(), true
					return nil
				}
			}
			return fmt.Errorf("no account %q", *id)
		})
	default:
		return 2, errors.New("profiles: list, add, set, remove or default")
	}
	if err != nil {
		return 1, err
	}
	b, err := json.Marshal(map[string]any{
		"profiles": s.Profiles, "version": 2, "default": s.Default, "fixed": s.Fixed, "folders": s.Folders,
	})
	if err != nil {
		return 1, err
	}
	fmt.Println(string(b))
	return 0, nil
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// limits is for the Mac app: every account's limits as JSON, {"<id>": {"windows": [...], "atLimit": false}}, or
// {"<id>": {"error": "..."}} for an account they couldn't be read for. Accounts are asked at once.
func limits() error {
	s, err := store.Load()
	if err != nil {
		return err
	}
	type answer struct {
		quota.Limits
		Error string `json:"error,omitempty"`
	}
	accounts := s.Accounts()
	out := make(map[string]answer, len(accounts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, a := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, err := quota.ForAccount(a.Dir())
			r := answer{Limits: l}
			if err != nil {
				r = answer{Error: err.Error()}
			}
			mu.Lock()
			out[a.ID] = r
			mu.Unlock()
		}()
	}
	wg.Wait()
	return json.NewEncoder(os.Stdout).Encode(out)
}
