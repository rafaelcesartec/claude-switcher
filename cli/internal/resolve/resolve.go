// Package resolve decides which account a claude command opens, without touching the terminal.
package resolve

import (
	"github.com/rafaelcesartec/claude-switcher/cli/internal/store"
)

type Action int

const (
	Open    Action = iota // run Claude Code in Dir
	Ask                   // show the menu, then open the account chosen
	Setup                 // claude --account with a person at the keyboard: the settings menu
	List                  // claude --account in a script or pipe: print the accounts
	Unknown               // claude --account <name> with no such account
	Limits                // claude --limits: every account's plan limits
)

type Decision struct {
	Action Action
	Dir    string   // the Claude Code folder to open ("" = main) for Open, and the fallback for the rest
	Args   []string // what goes on to Claude Code
	Why    string   // "folder" when this folder's account decided, for the line claude prints
	Name   string   // the name asked for, for Unknown
}

// skip: these act on the one shared Claude Code program, not on an account, so they never ask.
var skip = map[string]bool{"update": true, "upgrade": true, "install": true, "-v": true, "--version": true, "-h": true, "--help": true}

// Decide: an account named with --account wins, then the account of this folder (or the nearest one above it),
// then the default when claude doesn't ask; otherwise a person at the keyboard picks from the menu.
func Decide(args []string, cwd string, s store.State, tty bool) Decision {
	d := Decision{Action: Open, Dir: s.Default, Args: args}
	if len(args) > 0 && args[0] == "--limits" {
		return Decision{Action: Limits, Dir: s.Default}
	}
	if len(args) > 0 && args[0] == "--account" {
		if len(args) == 1 {
			if tty {
				d.Action = Setup
			} else {
				d.Action = List
			}
			d.Args = nil
			return d
		}
		a, ok := s.Find(args[1])
		if !ok {
			return Decision{Action: Unknown, Dir: s.Default, Name: args[1]}
		}
		d.Dir, d.Args = a.Dir(), args[2:]
		return d
	}
	if a, _, ok := s.FolderAccount(cwd); ok {
		d.Dir, d.Why = a.Dir(), "folder"
		return d
	}
	if !s.Fixed && tty && (len(args) == 0 || !skip[args[0]]) && len(s.Accounts()) > 1 {
		d.Action = Ask
	}
	return d
}

// Launcher is the Claude Code folder for a chat an editor starts (VS Code's claudeCode.claudeProcessWrapper):
// no one to ask there, so this folder's account, else the default one if claude always opens it, else the main
// account, as the editor did before.
func Launcher(cwd string, s store.State) string {
	if a, _, ok := s.FolderAccount(cwd); ok {
		return a.Dir()
	}
	if s.Fixed {
		return s.Default
	}
	return ""
}
