package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetUndoesItself(t *testing.T) {
	block := Begin + "\nclaude() { x; }\n" + End
	for _, rc := range []string{"", "export A=1\n", "export A=1", "a\n\n\nb\n"} {
		on := Set(rc, block)
		if !strings.Contains(on, block) || strings.Count(on, Begin) != 1 {
			t.Fatalf("Set(%q) = %q", rc, on)
		}
		if Set(on, block) != on {
			t.Errorf("adding twice changes %q", rc)
		}
		want := rc
		if rc == "export A=1" {
			want = rc + "\n"
		}
		if off := Set(on, ""); off != want {
			t.Errorf("removing from %q left %q", rc, off)
		}
	}
	// the Mac app's big zsh block and an earlier version's one give way to the new block
	old := "export A=1\n\n" + Begin + "\n_claude_accounts() {\n  lots\n}\n" + End + "\n\n" + legacyBegin + "\nold\n" + legacyEnd + "\n"
	if got := Set(old, block); got != "export A=1\n\n"+block+"\n" {
		t.Errorf("replacing old blocks: %q", got)
	}
}

func TestInstallUninstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SHELL", "/bin/bash")
	bashrc := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(bashrc, []byte("export A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := "/Applications/It's here/claude-switcher"
	if _, err := Install(home, bin, true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bashrc); Has(string(b)) {
		t.Fatal("update mode must not add a block where there was none")
	}
	if _, err := Install(home, bin, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(bashrc)
	if !Has(string(b)) {
		t.Fatal("no block in .bashrc")
	}
	if st, _ := os.Stat(bashrc); st.Mode().Perm() != 0o600 {
		t.Errorf("permissions changed to %v", st.Mode().Perm())
	}
	// the function really calls bin with every argument, spaces and quotes included
	if sh, err := exec.LookPath("bash"); err == nil {
		fake := filepath.Join(t.TempDir(), "it's here")
		if err := os.WriteFile(fake, []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		block := Targets(home, fake)[1].Block
		out, err := exec.Command(sh, "-c", block+"\nclaude -p 'two words' \"it's\"").Output()
		if err != nil || string(out) != "[run][--][-p][two words][it's]" {
			t.Errorf("bash claude() passed %q (%v)", out, err)
		}
	}
	if _, err := Uninstall(home); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bashrc); string(b) != "export A=1\n" {
		t.Errorf("uninstall left %q", b)
	}
}
