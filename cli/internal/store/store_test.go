package store

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The list as the Mac app writes it today (pretty JSON with sorted keys, escaped slashes).
const swiftList = `{
  "profiles" : [
    {
      "color" : "#D97757",
      "id" : "main",
      "name" : "Rafael",
      "plan" : "Max"
    },
    {
      "cli" : "\/home\/x\/.claude-accounts\/account-3\/code",
      "color" : "#3E9B6E",
      "desk" : "\/home\/x\/.claude-accounts\/account-3\/app",
      "id" : "account-3",
      "name" : "Engineer 1",
      "plan" : "Ultra"
    }
  ],
  "version" : 2
}`

func home(t *testing.T) string {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLoadAndUpdateKeepTheMacAppsList(t *testing.T) {
	home(t)
	write(t, "profiles.json", swiftList)
	write(t, "active-cli", "/home/x/.claude-accounts/account-3/code\n")
	write(t, "ask", "") // left by an earlier version: ignored
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Profiles) != 2 || s.Fixed || s.Default != "/home/x/.claude-accounts/account-3/code" {
		t.Fatalf("loaded %+v", s)
	}
	if a, ok := s.DefaultAccount(); !ok || a.Slug != "engineer-1" {
		t.Fatalf("default account: %+v %v", a, ok)
	}
	dir := t.TempDir()
	if _, err := Update(func(s *State) error { s.SetFolder(dir, "account-3"); s.Fixed = true; return nil }); err != nil {
		t.Fatal(err)
	}
	s, _ = Load()
	if !s.Fixed || s.Profiles[1].Desk == nil || *s.Profiles[1].Desk != "/home/x/.claude-accounts/account-3/app" {
		t.Fatalf("after update %+v", s)
	}
	if a, _, ok := s.FolderAccount(filepath.Join(dir)); !ok || a.ID != "account-3" {
		t.Fatalf("folder account lost: %+v", s.Folders)
	}
	if _, err := Update(func(s *State) error { s.Fixed = false; s.ClearFolder(dir); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ConfigDir(), "fixed")); !os.IsNotExist(err) {
		t.Fatal("fixed should be gone")
	}
}

func TestBrokenListIsLeftAlone(t *testing.T) {
	home(t)
	write(t, "profiles.json", `{"profiles": [`)
	if _, err := Load(); err == nil {
		t.Fatal("a broken list must not read as empty")
	}
	if _, err := Update(func(s *State) error { return nil }); err == nil {
		t.Fatal("Update must not write over a broken list")
	}
	if b, _ := os.ReadFile(filepath.Join(ConfigDir(), "profiles.json")); string(b) != `{"profiles": [` {
		t.Fatal("the broken list was changed")
	}
}

// Many writers at once, as the Mac app and a terminal could be: no change is lost.
func TestUpdatesDontLoseEachOther(t *testing.T) {
	home(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := Update(func(s *State) error {
				s.Profiles = append(s.Profiles, Profile{ID: "x" + strings.Repeat("i", i+1), CLI: Ptr("/x"), Name: Ptr("x")})
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	s, _ := Load()
	if len(s.Profiles) != 21 {
		t.Fatalf("got %d profiles, want 21", len(s.Profiles))
	}
}

func TestNameLink(t *testing.T) {
	home(t)
	acc := AccountsDir()
	if err := os.MkdirAll(filepath.Join(acc, "account-3"), 0o755); err != nil {
		t.Fatal(err)
	}
	SyncNameLink("account-3", "Engineer 1")
	if d, _ := os.Readlink(filepath.Join(acc, "engineer-1")); d != "account-3" {
		t.Fatalf("link = %q", d)
	}
	SyncNameLink("account-3", "Lead Dev")
	if _, err := os.Lstat(filepath.Join(acc, "engineer-1")); err == nil {
		t.Fatal("old link left behind")
	}
	SyncNameLink("account-3", "")
	if _, err := os.Lstat(filepath.Join(acc, "lead-dev")); err == nil {
		t.Fatal("link left after removal")
	}
}

func write(t *testing.T, name, s string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(ConfigDir(), name), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
