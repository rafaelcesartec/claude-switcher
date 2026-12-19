// Package shell adds the few lines that make each shell's claude go through claude-switcher, and takes them out.
package shell

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	Begin = "# >>> claude-switcher >>>"
	End   = "# <<< claude-switcher <<<"
	// earlier versions of the Mac app used these
	legacyBegin = "# >>> alternador-de-contas >>>"
	legacyEnd   = "# <<< alternador-de-contas <<<"
)

// Target is one shell's startup file and the block that goes in it.
type Target struct {
	Shell, File, Block string
	whole              bool // the file is ours alone (fish's conf.d): uninstall deletes it
	present            bool // the shell is in use here, so install creates the file if needed
}

func posixQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

const comment = "# claude asks which account to open, or opens this folder's or the default one; claude --account sets them."

// Targets lists every shell startup file claude-switcher knows, with the block for the program at bin.
func Targets(home, bin string) []Target {
	sh := filepath.Base(os.Getenv("SHELL"))
	posix := Begin + "\n" + comment + "\nclaude() { " + posixQuote(bin) + " run -- \"$@\"; }\n" + End
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	t := []Target{
		{Shell: "zsh", File: filepath.Join(home, ".zshrc"), Block: posix, present: sh == "zsh" || runtime.GOOS == "darwin"},
		{Shell: "bash", File: filepath.Join(home, ".bashrc"), Block: posix, present: sh == "bash"},
		{Shell: "fish", File: filepath.Join(home, ".config", "fish", "conf.d", "claude-switcher.fish"), whole: true,
			present: sh == "fish" || exists(filepath.Join(home, ".config", "fish")),
			Block:   Begin + "\n" + comment + "\nfunction claude\n    " + fishQuote(bin) + " run -- $argv\nend\n" + End},
	}
	// PowerShell passes the arguments on as they are typed; it has no use for the -- the others need
	ps := Begin + "\n" + comment + "\nfunction claude { & " + psQuote(bin) + " run @args }\n" + End
	if runtime.GOOS == "windows" {
		docs := filepath.Join(home, "Documents") // shortcut: a Documents folder moved elsewhere (OneDrive) isn't found
		_, pwsh := exec.LookPath("pwsh")
		t = append(t,
			Target{Shell: "PowerShell", File: filepath.Join(docs, "PowerShell", "Microsoft.PowerShell_profile.ps1"), Block: ps, present: pwsh == nil},
			Target{Shell: "Windows PowerShell", File: filepath.Join(docs, "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1"), Block: ps, present: true})
	} else {
		dir := filepath.Join(home, ".config", "powershell")
		t = append(t, Target{Shell: "PowerShell", File: filepath.Join(dir, "Microsoft.PowerShell_profile.ps1"), Block: ps, present: exists(dir)})
	}
	return t
}

// Set adds the block to a startup file's text (replacing any earlier one) or, with block "", takes it out;
// taking it out undoes adding it exactly.
func Set(text, block string) string {
	out := text
	for _, m := range [][2]string{{Begin, End}, {legacyBegin, legacyEnd}} {
		a := strings.Index(out, m[0])
		if a < 0 {
			continue
		}
		b := strings.Index(out[a:], m[1])
		if b < 0 {
			continue
		}
		lo, hi := a, a+b+len(m[1])
		if lo > 0 && out[lo-1] == '\n' {
			lo--
		}
		if hi < len(out) && out[hi] == '\n' {
			hi++
		}
		out = out[:lo] + out[hi:]
	}
	if block != "" {
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += "\n" + block + "\n"
	}
	return out
}

// Has: the text holds a block from this or an earlier version.
func Has(text string) bool {
	return strings.Contains(text, Begin) || strings.Contains(text, legacyBegin)
}

// Install writes the block for bin into each shell in use here; with update, only into files that have one already.
// It returns the shells it changed.
func Install(home, bin string, update bool) ([]string, error) {
	var changed []string
	var errs []error
	for _, t := range Targets(home, bin) {
		cur, err := os.ReadFile(t.File)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
			continue
		}
		if (update || !t.present) && !Has(string(cur)) {
			continue
		}
		next := Set(string(cur), t.Block)
		if t.whole {
			next = t.Block + "\n"
		}
		if next == string(cur) {
			continue
		}
		if err := write(t.File, next); err != nil {
			errs = append(errs, err)
			continue
		}
		changed = append(changed, t.Shell)
	}
	return changed, errors.Join(errs...)
}

// Uninstall takes the block out of every startup file that has one.
func Uninstall(home string) ([]string, error) {
	var changed []string
	var errs []error
	for _, t := range Targets(home, "") {
		cur, err := os.ReadFile(t.File)
		if err != nil || !Has(string(cur)) {
			continue
		}
		if t.whole {
			err = os.Remove(t.File)
		} else {
			err = write(t.File, Set(string(cur), ""))
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		changed = append(changed, t.Shell)
	}
	return changed, errors.Join(errs...)
}

// write keeps the file's permissions and, for a startup file that is a link (dotfiles), writes where it points.
func write(file, text string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(file); err == nil {
		mode = st.Mode().Perm()
	}
	return os.WriteFile(file, []byte(text), mode)
}
