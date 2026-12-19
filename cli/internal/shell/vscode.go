package shell

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// The Claude Code extension for VS Code runs its own copy of Claude Code, not the shell's claude. With this
// user setting it starts that copy through claude-switcher, which picks the folder's account (see launch in main).
const (
	wrapperKey     = `"claudeCode.claudeProcessWrapper"`
	wrapperComment = "// claude-switcher: Claude Code's chat opens this folder's account, like claude in the terminal"
)

var wrapperLine = regexp.MustCompile(`"claudeCode\.claudeProcessWrapper"[ \t]*:[ \t]*("(?:[^"\\]|\\.)*")`)

// Editor is one VS Code build's user settings file.
type Editor struct{ Name, File string }

// Editors are the VS Code builds installed here that run the Claude Code extension: the ones with a User folder.
func Editors(home string) []Editor {
	base := filepath.Join(home, ".config")
	switch runtime.GOOS {
	case "darwin":
		base = filepath.Join(home, "Library", "Application Support")
	case "windows":
		base = os.Getenv("APPDATA")
		if base == "" {
			base = filepath.Join(home, "AppData", "Roaming")
		}
	default:
		if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
			base = x
		}
	}
	var out []Editor
	for _, app := range []string{"Code", "Code - Insiders", "VSCodium", "Cursor"} {
		user := filepath.Join(base, app, "User")
		if st, err := os.Stat(user); err == nil && st.IsDir() {
			name := "VS Code"
			if app != "Code" {
				name = app
			}
			out = append(out, Editor{name, filepath.Join(user, "settings.json")})
		}
	}
	return out
}

// ours tells a claude-switcher program from another wrapper someone set (say, one that runs Claude in a container).
func ours(path string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(strings.ReplaceAll(path, `\`, "/"))), "claude-switcher")
}

// SetWrapper points a settings.json text (JSON with comments) at bin. A value already pointing at a
// claude-switcher is changed in place; with update, nothing is added where there was none; another program
// someone set is left alone (kept is true). The new line goes first in the object, so RemoveWrapper undoes it exactly.
func SetWrapper(text, bin string, update bool) (out string, kept bool) {
	val, _ := json.Marshal(bin)
	if m := wrapperLine.FindStringSubmatchIndex(text); m != nil {
		var cur string
		if json.Unmarshal([]byte(text[m[2]:m[3]]), &cur) != nil || !ours(cur) {
			return text, true
		}
		return text[:m[2]] + string(val) + text[m[3]:], false
	}
	if update {
		return text, false
	}
	open, next := braces(text)
	if open < 0 {
		return "{\n\t" + wrapperComment + "\n\t" + wrapperKey + ": " + string(val) + "\n}\n", false
	}
	ind := "\t"
	for _, l := range strings.Split(text[open+1:], "\n") {
		if t := strings.TrimLeft(l, " \t"); t != "" && t != "\r" {
			if w := l[:len(l)-len(t)]; w != "" {
				ind = w
			}
			break
		}
	}
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	entry := ind + wrapperComment + nl + ind + wrapperKey + ": " + string(val)
	at := open + 1
	switch {
	case next < len(text) && text[next] == '}': // an empty object: no comma, and its } on a line of its own
		return text[:at] + nl + entry + nl + text[at:], false
	case strings.HasPrefix(text[at:], nl): // the usual layout: the lines go right after the line with {
		at += len(nl)
		return text[:at] + entry + "," + nl + text[at:], false
	default:
		return text[:at] + nl + entry + "," + text[at:], false
	}
}

// RemoveWrapper takes out the line pointing at a claude-switcher, and the comment line above it.
func RemoveWrapper(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, wrapperKey) {
			continue
		}
		var cur string
		if m := wrapperLine.FindStringSubmatch(t); m == nil || json.Unmarshal([]byte(m[1]), &cur) != nil || !ours(cur) {
			return text, false
		}
		from := i
		if i > 0 {
			if p := strings.ToLower(strings.TrimSpace(lines[i-1])); strings.HasPrefix(p, "//") && strings.Contains(strings.ReplaceAll(p, " ", "-"), "claude-switcher") {
				from = i - 1
			}
		}
		return strings.Join(append(lines[:from:from], lines[i+1:]...), "\n"), true
	}
	return text, false
}

// braces finds the object's opening { and the first character after it that isn't space or a comment;
// open is -1 when there is no object yet.
func braces(text string) (open, next int) {
	open = -1
	for i := 0; i < len(text); i++ {
		switch {
		case strings.HasPrefix(text[i:], "//"):
			j := strings.IndexByte(text[i:], '\n')
			if j < 0 {
				return open, len(text)
			}
			i += j
		case strings.HasPrefix(text[i:], "/*"):
			j := strings.Index(text[i+2:], "*/")
			if j < 0 {
				return open, len(text)
			}
			i += j + 3
		case strings.ContainsRune(" \t\r\n\ufeff", rune(text[i])) || text[i] == 0xEF || text[i] == 0xBB || text[i] == 0xBF:
		case open < 0 && text[i] == '{':
			open = i
		default:
			return open, i
		}
	}
	return open, len(text)
}

// InstallEditors points each VS Code build's Claude Code chat at bin; the names it changed, and those whose own
// wrapper it left alone.
func InstallEditors(home, bin string, update bool) (changed, kept []string, err error) {
	var errs []error
	for _, e := range Editors(home) {
		cur, rerr := os.ReadFile(e.File)
		if rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			errs = append(errs, rerr)
			continue
		}
		next, k := SetWrapper(string(cur), bin, update)
		if k {
			kept = append(kept, e.Name)
		}
		if next == string(cur) {
			continue
		}
		if werr := write(e.File, next); werr != nil {
			errs = append(errs, werr)
			continue
		}
		changed = append(changed, e.Name)
	}
	return changed, kept, errors.Join(errs...)
}

// UninstallEditors takes claude-switcher out of each VS Code build's settings.
func UninstallEditors(home string) ([]string, error) {
	var changed []string
	var errs []error
	for _, e := range Editors(home) {
		cur, err := os.ReadFile(e.File)
		if err != nil {
			continue
		}
		next, ok := RemoveWrapper(string(cur))
		if !ok {
			continue
		}
		if err := write(e.File, next); err != nil {
			errs = append(errs, err)
			continue
		}
		changed = append(changed, e.Name)
	}
	return changed, errors.Join(errs...)
}

// Installed tells whether a shell or an editor already goes through claude-switcher.
func Installed(home string) bool {
	for _, t := range Targets(home, "") {
		if b, err := os.ReadFile(t.File); err == nil && Has(string(b)) {
			return true
		}
	}
	for _, e := range Editors(home) {
		if b, err := os.ReadFile(e.File); err == nil {
			if m := wrapperLine.FindStringSubmatch(string(b)); m != nil {
				var cur string
				if json.Unmarshal([]byte(m[1]), &cur) == nil && ours(cur) {
					return true
				}
			}
		}
	}
	return false
}
