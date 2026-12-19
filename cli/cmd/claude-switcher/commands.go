package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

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
	update := fs.Bool("update", false, "only rewrite blocks already there")
	bin := fs.String("bin", "", "the program the block calls (default: this one)")
	quiet := fs.Bool("quiet", false, "print nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *bin == "" {
		*bin = self()
	}
	changed, err := shell.Install(store.Home(), *bin, *update)
	if !*quiet {
		if len(changed) > 0 {
			fmt.Printf("claude now goes through Claude Switcher in %s. Open a new terminal to use it.\n", strings.Join(changed, ", "))
		} else if err == nil {
			fmt.Println("Nothing to change: claude already goes through Claude Switcher.")
		}
	}
	return err
}

func uninstall() error {
	changed, err := shell.Uninstall(store.Home())
	if len(changed) > 0 {
		fmt.Printf("claude is plain Claude Code again in %s (from the next terminal). Your accounts stay in %s.\n",
			strings.Join(changed, ", "), store.AccountsDir())
	} else if err == nil {
		fmt.Println("Nothing to change: no shell had Claude Switcher's lines.")
	}
	return err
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
