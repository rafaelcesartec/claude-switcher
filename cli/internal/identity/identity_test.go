package identity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSkipHomeNotice(t *testing.T) {
	dir := t.TempDir()
	read := func() map[string]any {
		var f map[string]any
		b, _ := os.ReadFile(filepath.Join(dir, ".claude.json"))
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	// no file yet: made with only the notice
	if err := SkipHomeNotice(dir); err != nil {
		t.Fatal(err)
	}
	if read()["seenNotifications"].(map[string]any)[homeNotice] != 1.0 {
		t.Fatal("notice not marked in a new file")
	}
	// a signed-in file keeps everything else
	os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"accountUuid":"u"},"seenNotifications":{"voice-call":3},"n":1.5}`), 0o600)
	if err := SkipHomeNotice(dir); err != nil {
		t.Fatal(err)
	}
	f := read()
	seen := f["seenNotifications"].(map[string]any)
	if seen[homeNotice] != 1.0 || seen["voice-call"] != 3.0 || f["n"] != 1.5 || f["oauthAccount"].(map[string]any)["accountUuid"] != "u" {
		t.Fatalf("other keys changed: %v", f)
	}
	if fi, _ := os.Stat(filepath.Join(dir, ".claude.json")); fi.Mode().Perm() != 0o600 {
		t.Fatal("file not private")
	}
	// a broken file is left alone, and the main account is never touched
	os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"half`), 0o600)
	if SkipHomeNotice(dir) != nil || SkipHomeNotice("") != nil {
		t.Fatal("error")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".claude.json")); string(b) != `{"half` {
		t.Fatal("broken file rewritten")
	}
}
