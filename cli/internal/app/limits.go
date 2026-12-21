package app

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rafaelcesartec/claude-switcher/cli/internal/quota"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/store"
	"github.com/rafaelcesartec/claude-switcher/cli/internal/termio"
)

// Limits is claude --limits: every account's limits, read at once. The account claude opens here is marked.
func Limits(s store.State, cwd string) {
	if !termio.TTY() { // plain text for a script or a pipe
		hi, lo, end = "", "", ""
	}
	s = Refresh(s)
	accounts := s.Accounts()
	here := ""
	if a, _, ok := s.FolderAccount(cwd); ok {
		here = a.ID
	} else if a, ok := s.DefaultAccount(); ok && s.Fixed {
		here = a.ID
	}
	lines := make([]string, len(accounts))
	var wg sync.WaitGroup
	for i, a := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines[i] = limitsLine(a)
		}()
	}
	wg.Wait()
	width := 0
	for _, a := range accounts {
		width = max(width, len([]rune(a.Label())))
	}
	for i, a := range accounts {
		mark := " "
		if a.ID == here {
			mark = hi + "➤" + end
		}
		fmt.Fprintf(out, "%s %d) %-*s  %s\n", mark, a.N, width, a.Label(), lines[i])
	}
	if here != "" {
		fmt.Fprintln(out, lo+"➤ the account claude opens in this folder"+end)
	}
}

var hi, lo, end = orange, dim, reset

func limitsLine(a store.Account) string {
	l, err := quota.ForAccount(a.Dir())
	if err != nil {
		return lo + "not known: " + err.Error() + end
	}
	var parts []string
	for _, w := range l.Windows {
		p := fmt.Sprintf("%s %3.0f%%", w.Name, w.Used*100)
		if w.Used >= 0.9 {
			p = hi + p + end
		}
		if !w.Reset.IsZero() {
			p += lo + " · resets " + when(w.Reset) + end
		}
		parts = append(parts, p)
	}
	if l.AtLimit {
		parts = append(parts, hi+"at its limit"+end)
	}
	if len(parts) == 0 {
		return lo + "no limits reported" + end
	}
	return strings.Join(parts, "   ")
}

// when: "14:00" today, "Mon 14:00" this week, "Jan 2 14:00" after that.
func when(t time.Time) string {
	t, now := t.Local(), time.Now()
	switch {
	case t.Format("2006-01-02") == now.Format("2006-01-02"):
		return t.Format("15:04")
	case t.Sub(now) < 6*24*time.Hour:
		return t.Format("Mon 15:04")
	default:
		return t.Format("Jan 2 15:04")
	}
}
