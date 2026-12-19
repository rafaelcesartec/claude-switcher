package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const bin = "/Users/x/.local/bin/claude-switcher"

func TestSetWrapper(t *testing.T) {
	for _, in := range []string{
		"{\n\t\"editor.fontSize\": 14,\n\t// my note\n\t\"a\": [1, 2]\n}\n",
		"{\n  \"a\": 1\n}",
		"// top comment\n{\r\n    \"a\": 1\r\n}\r\n",
		"{\n\t\"a\": 1,\n}\n", // a trailing comma, which VS Code accepts
	} {
		out, kept := SetWrapper(in, bin, false)
		if kept || !strings.Contains(out, wrapperKey+`: "`+bin+`",`) {
			t.Fatalf("not added:\n%s", out)
		}
		if again, _ := SetWrapper(out, bin, false); again != out {
			t.Errorf("a second install changed it:\n%s", again)
		}
		if back, ok := RemoveWrapper(out); !ok || back != in {
			t.Errorf("remove doesn't undo add:\n%q\n%q", in, back)
		}
	}
	// indentation follows the file's
	if out, _ := SetWrapper("{\n  \"a\": 1\n}", bin, false); !strings.Contains(out, "\n  "+wrapperKey) {
		t.Errorf("indent:\n%s", out)
	}
	// empty object, empty file
	if out, _ := SetWrapper("{}", bin, false); out != "{\n\t"+wrapperComment+"\n\t"+wrapperKey+`: "`+bin+`"`+"\n}" {
		t.Errorf("empty object:\n%s", out)
	}
	if out, _ := SetWrapper("", bin, false); !strings.HasPrefix(out, "{\n") || !strings.Contains(out, bin) {
		t.Errorf("empty file:\n%s", out)
	}
	// a path from the app is moved to the new one in place, even in update mode
	old := "{\n\t\"a\": 1,\n\t" + wrapperKey + ": \"/Users/x/Applications/Claude Switcher.app/Contents/MacOS/claude-switcher\"\n}"
	if out, _ := SetWrapper(old, bin, true); out != strings.Replace(old, "/Users/x/Applications/Claude Switcher.app/Contents/MacOS/claude-switcher", bin, 1) {
		t.Errorf("moved:\n%s", out)
	}
	// update adds nothing where there was nothing
	if out, _ := SetWrapper("{\n\t\"a\": 1\n}", bin, true); out != "{\n\t\"a\": 1\n}" {
		t.Errorf("update added:\n%s", out)
	}
	// another program someone set stays, both ways
	other := "{\n\t" + wrapperKey + ": \"/opt/run-in-docker\"\n}"
	if out, kept := SetWrapper(other, bin, false); out != other || !kept {
		t.Errorf("another wrapper replaced:\n%s", out)
	}
	if _, ok := RemoveWrapper(other); ok {
		t.Error("another wrapper removed")
	}
	// a Windows path is written as JSON
	if out, _ := SetWrapper("{}", `C:\Users\x\go\bin\claude-switcher.exe`, false); !strings.Contains(out, `"C:\\Users\\x\\go\\bin\\claude-switcher.exe"`) {
		t.Errorf("windows path:\n%s", out)
	}
	// the earlier hand-made line and its comment come out too
	hand := "{\n\t\"a\": 1,\n\t// Claude Switcher: the chat opens in this folder's account\n\t" + wrapperKey + ": \"/x/claude-switcher\"\n}"
	if back, ok := RemoveWrapper(hand); !ok || back != "{\n\t\"a\": 1,\n}" {
		t.Errorf("hand-made line:\n%q", back)
	}
}

func TestInstallEditors(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the folder layout below is the Mac's")
	}
	home := t.TempDir()
	user := filepath.Join(home, "Library", "Application Support", "Code", "User")
	if err := os.MkdirAll(user, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(user, "settings.json")
	if Installed(home) {
		t.Fatal("installed before install")
	}
	// no settings.json yet: made
	if changed, _, err := InstallEditors(home, bin, false); err != nil || len(changed) != 1 || changed[0] != "VS Code" {
		t.Fatalf("install: %v %v", changed, err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), bin) || !Installed(home) {
		t.Fatalf("settings: %s", b)
	}
	if changed, _ := UninstallEditors(home); len(changed) != 1 {
		t.Fatal("uninstall")
	}
	if b, _ := os.ReadFile(file); strings.Contains(string(b), "claude") {
		t.Fatalf("left: %s", b)
	}
	// VS Code not installed: nothing made
	if changed, _, _ := InstallEditors(t.TempDir(), bin, false); len(changed) != 0 {
		t.Fatal("made settings for an editor that isn't there")
	}
}
