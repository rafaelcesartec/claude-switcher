package resolve

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rafaelcesartec/claude-switcher/cli/internal/store"
)

func state(t *testing.T) (store.State, string) {
	root := t.TempDir()
	eng := filepath.Join(root, "acc", "account-3", "code")
	s := store.State{
		Profiles: []store.Profile{
			{ID: "main", Name: store.Ptr("Rafael"), Plan: store.Ptr("Max")},
			{ID: "account-3", CLI: store.Ptr(eng), Name: store.Ptr("Engineer 1"), Plan: store.Ptr("Ultra")},
			{ID: "account-4", CLI: store.Ptr(filepath.Join(root, "pending"))}, // no login yet: not in the list
		},
		Folders: map[string]string{},
	}
	return s, eng
}

func TestDecide(t *testing.T) {
	s, eng := state(t)
	work := filepath.Join(t.TempDir(), "lead2go")
	sub := filepath.Join(work, "api")
	other := work + "-old" // shares a prefix with work, not a folder boundary
	for _, d := range []string{sub, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if got := len(s.Accounts()); got != 2 {
		t.Fatalf("accounts = %d, want 2 (the one waiting for its login is left out)", got)
	}
	// asks by default, only with a person at the keyboard, and not for update, -v and the rest
	if d := Decide(nil, other, s, true); d.Action != Ask {
		t.Errorf("no folder, asks: got %v", d.Action)
	}
	if d := Decide([]string{"-p", "hi"}, other, s, false); d.Action != Open || d.Dir != "" {
		t.Errorf("a pipe opens the default without asking: %+v", d)
	}
	if d := Decide([]string{"update"}, other, s, true); d.Action != Open {
		t.Errorf("update doesn't ask: %+v", d)
	}
	// fixed: the default straight away
	s.Fixed, s.Default = true, eng
	if d := Decide([]string{"-c"}, other, s, true); d.Action != Open || d.Dir != eng || d.Args[0] != "-c" {
		t.Errorf("fixed opens the default: %+v", d)
	}
	s.Fixed, s.Default = false, ""
	// this folder's account, for it and the folders below it, and not for a folder that only shares its prefix
	s.SetFolder(work, "account-3")
	if d := Decide(nil, sub, s, true); d.Action != Open || d.Dir != eng || d.Why != "folder" {
		t.Errorf("subfolder follows the folder's account: %+v", d)
	}
	if d := Decide(nil, other, s, true); d.Action != Ask {
		t.Errorf("lead2go-old isn't lead2go: %+v", d)
	}
	// --account wins over the folder
	if d := Decide([]string{"--account", "rafael", "-c"}, sub, s, true); d.Dir != "" || len(d.Args) != 1 || d.Args[0] != "-c" {
		t.Errorf("--account rafael: %+v", d)
	}
	if d := Decide([]string{"--account", "2"}, other, s, true); d.Dir != eng {
		t.Errorf("--account 2: %+v", d)
	}
	if d := Decide([]string{"--account", "nobody"}, other, s, true); d.Action != Unknown || d.Name != "nobody" {
		t.Errorf("unknown account: %+v", d)
	}
	if d := Decide([]string{"--account"}, other, s, true); d.Action != Setup {
		t.Errorf("--account alone is the settings menu: %+v", d)
	}
	if d := Decide([]string{"--account"}, other, s, false); d.Action != List {
		t.Errorf("--account in a pipe lists: %+v", d)
	}
	// a folder whose account was deleted falls back to asking
	s.SetFolder(work, "account-9")
	if d := Decide(nil, sub, s, true); d.Action != Ask {
		t.Errorf("folder of a deleted account: %+v", d)
	}
	s.ClearFolder(work)
	if len(s.Folders) != 0 {
		t.Errorf("ClearFolder left %v", s.Folders)
	}
}

// Same short names as the Mac app's folderSlug (cases printed by the Swift code).
func TestSlug(t *testing.T) {
	for name, want := range map[string]string{
		"Engineer 1": "engineer-1", "Rafaél Silva": "rafael-silva", "  João  da   Silva!! ": "joao-da-silva",
		"ÇÃÕ ñ ü": "cao-n-u", "Ærøskøbing": "ærøskøbing", "x/y:z": "x-y-z", "": "", "!!!": "",
		"ŁÓDŹ": "łodz", "İstanbul": "istanbul", "日本 語": "日本-語", "Ünïcödé-Test_2": "unicode-test-2",
		"ß straße": "ß-straße", "Œuvre": "œuvre",
	} {
		if got := store.Slug(name); got != want {
			t.Errorf("Slug(%q) = %q, want %q", name, got, want)
		}
	}
	s := store.State{Profiles: []store.Profile{
		{ID: "main", Name: store.Ptr("Ana")},
		{ID: "a2", CLI: store.Ptr("/x"), Name: store.Ptr("Ána")},
		{ID: "a3", CLI: store.Ptr("/y"), Name: store.Ptr("!!!")},
	}}
	var got []string
	for _, a := range s.Accounts() {
		got = append(got, a.Slug)
	}
	if want := "ana ana-2 account-3"; join(got) != want {
		t.Errorf("slugs = %q, want %q", join(got), want)
	}
}

func join(l []string) string {
	out := ""
	for i, s := range l {
		if i > 0 {
			out += " "
		}
		out += s
	}
	return out
}

func TestLauncher(t *testing.T) {
	s, eng := state(t)
	work := filepath.Join(t.TempDir(), "lead2go")
	if err := os.MkdirAll(filepath.Join(work, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	s.Default = eng // the default, but asking each time: an editor gets the main account
	if got := Launcher(other, s); got != "" {
		t.Errorf("asking each time: %q, want the main account", got)
	}
	s.Fixed = true
	if got := Launcher(other, s); got != eng {
		t.Errorf("fixed: %q, want the default", got)
	}
	s.Fixed, s.Default = false, ""
	s.SetFolder(work, "account-3")
	if got := Launcher(filepath.Join(work, "api"), s); got != eng {
		t.Errorf("a folder inside the work folder: %q, want its account", got)
	}
}

func TestLimits(t *testing.T) {
	s, _ := state(t)
	for _, tty := range []bool{true, false} {
		if d := Decide([]string{"--limits"}, t.TempDir(), s, tty); d.Action != Limits || d.Args != nil {
			t.Errorf("--limits (tty %v): %+v", tty, d)
		}
	}
	if d := Decide([]string{"-p", "--limits"}, t.TempDir(), s, false); d.Action != Open {
		t.Errorf("--limits after another option goes on to Claude Code: %+v", d)
	}
}
