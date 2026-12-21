package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestShareHistory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need developer mode on Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	work := filepath.Join(home, "work", "lead2go")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	name, _ := projectName(Canon(work))
	main := filepath.Join(home, ".claude", "projects", name)
	acct := filepath.Join(AccountsDir(), "account-3", "code")
	write := func(p string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// the main account's conversations there move to the account's, and its folder becomes a link to that
	write(filepath.Join(main, "old.jsonl"))
	write(filepath.Join(main, "old", "custom-title.json"))
	write(filepath.Join(main, "memory", "MEMORY.md"))
	write(filepath.Join(acct, "projects", name, "work.jsonl"))
	write(filepath.Join(acct, "projects", name, "memory", "MEMORY.md"))
	for i := 0; i < 2; i++ { // a second start changes nothing
		if err := ShareHistory(work, acct); err != nil {
			t.Fatal(err)
		}
	}
	if dest, err := os.Readlink(main); err != nil || dest != filepath.Join(acct, "projects", name) {
		t.Fatalf("link: %q %v", dest, err)
	}
	for _, f := range []string{"old.jsonl", "old/custom-title.json", "work.jsonl"} {
		if _, err := os.Stat(filepath.Join(main, f)); err != nil {
			t.Errorf("%s not seen through the link: %v", f, err)
		}
	}
	// both had a memory of the folder: the main account's waits beside the link
	if _, err := os.Stat(filepath.Join(main+".main-account", "memory", "MEMORY.md")); err != nil {
		t.Errorf("main account's memory not kept aside: %v", err)
	}
	// the folder goes back to the main account: the link goes, its memory comes back, the conversations stay
	if err := ShareHistory(work, ""); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(main); err != nil || !fi.IsDir() {
		t.Errorf("main account's folder not back: %v", err)
	}
	if _, err := os.Stat(filepath.Join(main, "memory", "MEMORY.md")); err != nil {
		t.Errorf("main account's memory not back: %v", err)
	}
	if err := os.RemoveAll(main); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(acct, "projects", name, "old.jsonl")); err != nil {
		t.Error("moved conversation lost")
	}
	// a link someone else made stays
	other := t.TempDir()
	if err := os.Symlink(other, main); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{acct, ""} {
		if err := ShareHistory(work, d); err != nil {
			t.Fatal(err)
		}
		if dest, _ := os.Readlink(main); dest != other {
			t.Fatalf("someone else's link replaced: %q", dest)
		}
	}
}
