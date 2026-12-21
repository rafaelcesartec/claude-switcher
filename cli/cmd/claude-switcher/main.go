// claude-switcher: more than one Claude account in the terminal. People don't call it: the shell's claude does
// (claude-switcher install sets that up once), so claude asks which account to open, or opens this folder's
// or the default one. claude --account changes those settings.
package main

import (
	"fmt"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/identity"
	"os"
	"path/filepath"
	"strings"

	"github.com/rafaelcesartec/claude-switcher/cli/internal/app"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/resolve"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/store"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/termio"
)

var version = "dev"

const usage = `claude-switcher: more than one Claude account in the terminal.

  claude-switcher install     makes claude ask which account to open (adds a few lines to your shell's startup file),
                              and VS Code's Claude Code chat open this folder's account (one line in its settings)
  claude-switcher uninstall   takes those lines out again

Then, in the terminal:
  claude                      asks which account to open, or opens this folder's or the default one
  claude --account            sets the default account, this folder's account, adds or deletes accounts
  claude --account <name>     opens that account this time only
  claude --limits             every account's plan limits: 5 hours, week, per model
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Print(usage)
		return
	}
	var err error
	code := 0
	if bundled, rest, ok := launcherArgs(args); ok {
		code, err = launch(bundled, rest)
	} else {
		code, err = command(args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-switcher: "+err.Error())
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func command(args []string) (code int, err error) {
	switch args[0] {
	case "run":
		rest := args[1:]
		if len(rest) > 0 && rest[0] == "--" {
			rest = rest[1:]
		}
		code, err = run(rest)
	case "install":
		err = install(args[1:])
	case "uninstall":
		err = uninstall()
	case "profiles":
		code, err = profiles(args[1:])
	case "limits":
		err = limits()
	case "version", "--version", "-v":
		fmt.Println(version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		code = 2
	}
	return code, err
}

// launcherArgs tells a start from VS Code's Claude Code extension, with this program as its
// claudeCode.claudeProcessWrapper: the extension puts the path of its own Claude Code first, if it has one,
// then Claude Code's options. bundled is "" when it has none.
func launcherArgs(args []string) (bundled string, rest []string, ok bool) {
	first := args[0]
	if filepath.IsAbs(first) && strings.HasPrefix(strings.ToLower(filepath.Base(first)), "claude") {
		if fi, err := os.Stat(first); err == nil && !fi.IsDir() {
			return first, args[1:], true
		}
	}
	if strings.HasPrefix(first, "-") && !map[string]bool{"-v": true, "--version": true, "-h": true, "--help": true}[first] {
		return "", args, true
	}
	return "", nil, false
}

// launch opens the extension's chat in this folder's account; nothing asks or prints, the extension reads the output.
func launch(bundled string, args []string) (int, error) {
	claude := bundled
	if claude == "" {
		var err error
		if claude, err = termio.Claude(); err != nil {
			return 127, err
		}
	}
	dir := ""
	if os.Getenv("CLAUDE_CONFIG_DIR") == "" { // one set in the extension's own settings wins
		if s, err := store.Load(); err == nil {
			cwd, _ := os.Getwd()
			dir = resolve.Launcher(cwd, s)
			shareHistory(cwd)
		}
	}
	_ = identity.SkipHomeNotice(dir)
	return 1, termio.Run(claude, args, termio.Env(dir))
}

// shareHistory makes the extension's list of cwd's conversations the one of the account the folder opens
// (store.ShareHistory). It reads the list again: claude may have just set this folder's account.
func shareHistory(cwd string) {
	s, err := store.Load()
	if err != nil {
		return
	}
	dir := ""
	if a, _, ok := s.FolderAccount(cwd); ok {
		dir = a.Dir()
	}
	_ = store.ShareHistory(cwd, dir)
}

// run is what the shell's claude calls: pick the account, then become Claude Code.
func run(args []string) (int, error) {
	claude, cerr := termio.Claude()
	s, err := store.Load()
	if err != nil {
		// a broken list must never keep Claude Code from starting
		fmt.Fprintln(os.Stderr, "claude-switcher: "+err.Error()+"; opening Claude Code without choosing an account")
		if cerr != nil {
			return 127, cerr
		}
		return 1, termio.Run(claude, args, os.Environ())
	}
	cwd, _ := os.Getwd()
	d := resolve.Decide(args, cwd, s, termio.TTY())
	switch d.Action {
	case resolve.List:
		list(s, cwd)
		return 0, nil
	case resolve.Limits:
		app.Limits(s, cwd)
		return 0, nil
	case resolve.Unknown:
		fmt.Fprintf(os.Stderr, "No account named %s.\n", d.Name)
		list(s, cwd)
		return 1, nil
	case resolve.Setup:
		err := app.Setup(s, cwd)
		termio.FlushInput() // late terminal replies would otherwise show up at the shell's prompt
		return 0, err
	case resolve.Ask:
		a, here, ok := app.Choose(s, cwd)
		if !ok {
			return 1, nil
		}
		note := ""
		if here {
			if _, err := store.Update(func(s *store.State) error { s.SetFolder(cwd, a.ID); return nil }); err != nil {
				return 1, err
			}
			note = "always in " + store.ShortPath(store.Canon(cwd))
		}
		app.Banner(a, note)
		d.Dir = a.Dir()
	case resolve.Open:
		if d.Why == "folder" && termio.TTY() && interactive(args) {
			if a, _, ok := s.FolderAccount(cwd); ok {
				app.Banner(a, "this folder's account")
			}
		}
	}
	if cerr != nil {
		return 127, cerr
	}
	shareHistory(cwd)
	_ = identity.SkipHomeNotice(d.Dir) // each account keeps its own instructions: no notice that the main one's don't load
	return 1, termio.Run(claude, d.Args, termio.Env(d.Dir))
}

// list is claude --account outside a terminal: "  1) Rafael · Max  (rafael, current)".
func list(s store.State, cwd string) {
	folder, _, mapped := s.FolderAccount(cwd)
	for _, a := range s.Accounts() {
		tags := []string{a.Slug}
		if s.Fixed && a.Dir() == s.Default {
			tags = append(tags, "current")
		}
		if mapped && a.ID == folder.ID {
			tags = append(tags, "this folder")
		}
		fmt.Printf("  %d) %s  (%s)\n", a.N, a.Label(), strings.Join(tags, ", "))
	}
}

// interactive: Claude Code opens its own screen, so a line about the account above it helps; not for -p (its
// output may be read by something else), update, -v and the like.
func interactive(args []string) bool {
	for _, a := range args {
		if a == "-p" || a == "--print" {
			return false
		}
	}
	return len(args) == 0 || !map[string]bool{"update": true, "upgrade": true, "install": true, "doctor": true,
		"mcp": true, "auth": true, "config": true, "-v": true, "--version": true, "-h": true, "--help": true}[args[0]]
}
