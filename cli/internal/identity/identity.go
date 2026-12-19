// Package identity reads who is signed in to a Claude Code folder, from the .claude.json Claude Code keeps there.
package identity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Identity struct {
	Name, Email, Plan, Account string
}

// Read is the account signed in to Claude Code in dir; "" is the main account, whose file is ~/.claude.json.
// ok is false before any login.
func Read(dir, home string) (Identity, bool) {
	file := filepath.Join(home, ".claude.json")
	if dir != "" {
		file = filepath.Join(dir, ".claude.json")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return Identity{}, false
	}
	var f struct {
		OAuth *struct {
			AccountUUID string `json:"accountUuid"`
			DisplayName string `json:"displayName"`
			Email       string `json:"emailAddress"`
			OrgTier     string `json:"organizationRateLimitTier"`
			UserTier    string `json:"userRateLimitTier"`
			OrgType     string `json:"organizationType"`
		} `json:"oauthAccount"`
	}
	if json.Unmarshal(b, &f) != nil || f.OAuth == nil || f.OAuth.AccountUUID == "" {
		return Identity{}, false
	}
	o := f.OAuth
	id := Identity{Name: o.DisplayName, Email: o.Email, Account: o.AccountUUID, Plan: PlanName(o.OrgType)}
	tier := o.OrgTier
	if tier == "" {
		tier = o.UserTier
	}
	if strings.HasSuffix(tier, "max_20x") {
		id.Plan = "Ultra" // Claude shows the Max 20x tier as "Ultra"
	}
	if id.Name == "" && id.Email != "" {
		id.Name, _, _ = strings.Cut(id.Email, "@")
	}
	return id, true
}

// PlanName: "claude_max" -> "Max", "claude_team_plus" -> "Team Plus", "pro" -> "Pro".
func PlanName(s string) string {
	s = strings.TrimPrefix(s, "claude_")
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// homeNotice is the notice Claude Code shows once in a folder of its own: "~/.claude/CLAUDE.md and ~/.claude/rules
// no longer load here because CLAUDE_CONFIG_DIR is set". Each account keeping its own instructions is the point here.
const homeNotice = "home-instructions-not-loaded"

// SkipHomeNotice marks that notice seen in an added account's .claude.json, creating the file if Claude Code
// hasn't yet; every other key stays as it is. shortcut: the key is Claude Code's own, so if it renames it the
// notice shows once again, until this follows.
func SkipHomeNotice(dir string) error {
	if dir == "" {
		return nil
	}
	file := filepath.Join(dir, ".claude.json")
	f := map[string]json.RawMessage{}
	b, err := os.ReadFile(file)
	switch {
	case err == nil:
		if json.Unmarshal(b, &f) != nil {
			return nil // a file Claude Code is in the middle of writing, or broken: leave it to Claude Code
		}
	case !os.IsNotExist(err):
		return err
	}
	seen := map[string]json.RawMessage{}
	if raw, ok := f["seenNotifications"]; ok && json.Unmarshal(raw, &seen) != nil {
		return nil
	}
	if _, ok := seen[homeNotice]; ok {
		return nil
	}
	seen[homeNotice] = json.RawMessage("1")
	if f["seenNotifications"], err = json.Marshal(seen); err != nil {
		return err
	}
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := file + ".claude-switcher.tmp"
	if err := os.WriteFile(tmp, append(out, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}
