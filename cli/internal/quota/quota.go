// Package quota reads each account's plan limits: how much of its 5-hour, weekly and per-model limits is used.
package quota

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/rafaelcesartec/claude-switcher/cli/internal/store"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/termio"
)

// Login is the access token of the account's own Claude Code login in dir ("" = main), while it hasn't expired.
// Claude Code renews it whenever that account runs; this never does, so it never races Claude Code over it.
func Login(dir string) (string, bool) {
	var b []byte
	var err error
	if runtime.GOOS == "darwin" {
		svc := "Claude Code-credentials"
		if dir != "" { // Claude Code names it after its CLAUDE_CONFIG_DIR as given: NFC, not resolved
			sum := sha256.Sum256([]byte(norm.NFC.String(dir)))
			svc += "-" + hex.EncodeToString(sum[:])[:8]
		}
		b, err = exec.Command("/usr/bin/security", "find-generic-password", "-s", svc, "-w").Output()
	}
	if runtime.GOOS != "darwin" || err != nil {
		if dir == "" {
			dir = filepath.Join(store.Home(), ".claude")
		}
		b, err = os.ReadFile(filepath.Join(dir, ".credentials.json"))
	}
	if err != nil {
		return "", false
	}
	var c struct {
		OAuth struct {
			AccessToken string `json:"accessToken"`
			ExpiresAt   int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(b, &c) != nil || c.OAuth.AccessToken == "" {
		return "", false
	}
	if time.Now().Add(time.Minute).UnixMilli() >= c.OAuth.ExpiresAt {
		return "", false
	}
	return c.OAuth.AccessToken, true
}

// ForAccount reads an account's limits with its own Claude Code login: all of them (5h, week, per model), else, if
// Anthropic won't answer that now, the 5h and weekly ones. A login that has expired is woken first by Claude Code
// itself (one tiny request it keeps no conversation of), so this never writes a login and never races Claude Code
// over one.
func ForAccount(dir string) (Limits, error) {
	tok, ok := Login(dir)
	if !ok {
		wake(dir)
		if tok, ok = Login(dir); !ok {
			return Limits{}, errors.New("not signed in to Claude Code")
		}
	}
	if l, err := Usage(tok); err == nil {
		return l, nil
	}
	return Probe(tok)
}

// usageURL: shortcut: the endpoint Claude Code's /usage reads, not a public API; it answers only about 30 times an
// hour per account, so callers read it minutes apart.
var usageURL = "https://api.anthropic.com/api/oauth/usage"

// Usage reads every limit of the account a login signs in to.
func Usage(tok string) (Limits, error) {
	req, err := http.NewRequest("GET", usageURL, nil)
	if err != nil {
		return Limits{}, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("User-Agent", "claude-switcher")
	resp, err := client.Do(req)
	if err != nil {
		return Limits{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Limits{}, fmt.Errorf("Anthropic answered %d", resp.StatusCode)
	}
	var u struct {
		Limits []struct {
			Kind    string     `json:"kind"`
			Percent float64    `json:"percent_precise"`
			Resets  *time.Time `json:"resets_at"`
			Scope   *struct {
				Model *struct {
					Name string `json:"display_name"`
				} `json:"model"`
			} `json:"scope"`
		} `json:"limits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return Limits{}, err
	}
	var l Limits
	for _, x := range u.Limits {
		w := Window{Used: x.Percent / 100}
		switch {
		case x.Kind == "session":
			w.Name = "5h"
		case x.Kind == "weekly_all":
			w.Name = "week"
		case x.Kind == "weekly_scoped" && x.Scope != nil && x.Scope.Model != nil && x.Scope.Model.Name != "":
			w.Name = x.Scope.Model.Name
		default:
			continue
		}
		if x.Resets != nil {
			w.Reset = *x.Resets
		}
		l.AtLimit = l.AtLimit || w.Used >= 1
		l.Windows = append(l.Windows, w)
	}
	if len(l.Windows) == 0 {
		return l, errors.New("no limits in Anthropic's answer")
	}
	return l, nil
}

// wake runs Claude Code once in dir so it renews its login.
func wake(dir string) {
	claude, err := termio.Claude()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, claude, "-p", "--no-session-persistence", "--model", "haiku", "--max-turns", "1", ".")
	c.Dir = os.TempDir() // not a project: nothing of this run belongs to the folder claude was called from
	c.Env = termio.Env(dir)
	if dir == "" {
		c.Env = slices.DeleteFunc(c.Env, func(kv string) bool { return strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") })
	}
	_ = c.Run()
}

// Window is one of the account's limits: how much of it is used (0-1) and when it starts over.
type Window struct {
	Name  string    `json:"name"` // "5h", "week"
	Used  float64   `json:"used"`
	Reset time.Time `json:"reset"`
}

type Limits struct {
	Windows []Window `json:"windows"`
	AtLimit bool     `json:"atLimit"`
}

// probeURL and probeModel: shortcut: limits come from the headers of a 1-token request, the way Claude Code learns
// them; if the model id is retired the probe fails with 404 until it is updated here.
var (
	probeURL   = "https://api.anthropic.com/v1/messages"
	probeModel = "claude-haiku-5-5"
	client     = &http.Client{Timeout: 20 * time.Second}
)

// Probe asks for the account's limits with one tiny request (one output token of Haiku, spent from that account).
func Probe(tok string) (Limits, error) {
	body, _ := json.Marshal(map[string]any{
		"model": probeModel, "max_tokens": 1,
		"system":   "You are Claude Code, Anthropic's official CLI for Claude.", // the only prompt a Claude login is served with
		"messages": []map[string]string{{"role": "user", "content": "."}},
	})
	req, err := http.NewRequest("POST", probeURL, bytes.NewReader(body))
	if err != nil {
		return Limits{}, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	req.Header.Set("User-Agent", "claude-switcher")
	resp, err := client.Do(req)
	if err != nil {
		return Limits{}, err
	}
	defer resp.Body.Close()
	l := parse(resp.Header)
	switch {
	case resp.StatusCode == http.StatusOK, l.AtLimit && resp.StatusCode == http.StatusTooManyRequests:
		return l, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return l, errors.New("its login was refused")
	default:
		return l, fmt.Errorf("Anthropic answered %d", resp.StatusCode)
	}
}

func parse(h http.Header) Limits {
	l := Limits{AtLimit: h.Get("anthropic-ratelimit-unified-status") == "rejected"}
	for _, w := range []struct{ key, name string }{{"5h", "5h"}, {"7d", "week"}} {
		used, err := strconv.ParseFloat(h.Get("anthropic-ratelimit-unified-"+w.key+"-utilization"), 64)
		if err != nil {
			continue
		}
		win := Window{Name: w.name, Used: used}
		if sec, err := strconv.ParseInt(h.Get("anthropic-ratelimit-unified-"+w.key+"-reset"), 10, 64); err == nil {
			win.Reset = time.Unix(sec, 0)
		}
		l.Windows = append(l.Windows, win)
	}
	return l
}
