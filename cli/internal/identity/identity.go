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
			AccountUUID   string `json:"accountUuid"`
			DisplayName   string `json:"displayName"`
			Email         string `json:"emailAddress"`
			OrgTier       string `json:"organizationRateLimitTier"`
			UserTier      string `json:"userRateLimitTier"`
			OrgType       string `json:"organizationType"`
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
