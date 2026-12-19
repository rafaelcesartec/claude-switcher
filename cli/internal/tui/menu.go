// Package tui is the account menu: drawn under the prompt like the zsh menu it replaces, not full screen,
// worked with the arrows, j/k, numbers, Enter, Q/Esc or the mouse, and erased when done.
package tui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type Item struct {
	Label, Detail string
}

// Key is an extra key the menu takes besides Enter, shown in its footer (as Hint) when Allowed for the selected line.
type Key struct {
	Key     string                // "f"
	Hint    string                // "F always in this folder"
	Allowed func(index int) bool // nil: on every line
}

type Options struct {
	Title    string
	Items    []Item
	Selected int // 0-based
	Keys     []Key
}

// Result is the line chosen and how: Key is "" for Enter, a number or a click, else the extra key pressed.
type Result struct {
	Index int
	Key   string
}

// The same colors the zsh menu used: Claude's orange, cyan for the selected line, dim for details.
const (
	orange = "\x1b[38;5;173m"
	cyan   = "\x1b[36m"
	dim    = "\x1b[2m"
	reset  = "\x1b[0m"
)

type model struct {
	o       Options
	sel     int
	result  *Result
	done    bool
	ready   bool // the menu waits for the cursor's row (to map clicks) before drawing anything
	known   bool // the terminal said where its cursor is; without that there is no mouse
	top     int  // the terminal row of the title line
	start   int  // the cursor's row when the menu started
	height  int
}

type waited struct{}

func (m model) Init() tea.Cmd {
	// with nothing drawn yet, the cursor's row is where the menu's first line goes
	return tea.Batch(tea.RequestCursorPosition, tea.Tick(400*time.Millisecond, func(time.Time) tea.Msg { return waited{} }))
}

func (m model) lines() int { return len(m.o.Items) + 4 }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	n := len(m.o.Items)
	switch msg := msg.(type) {
	case tea.CursorPositionMsg:
		if !m.ready {
			m.ready, m.known, m.start = true, true, msg.Y
			m.place()
		}
	case waited:
		m.ready = true // the terminal didn't say where its cursor is: keys only
	case tea.WindowSizeMsg:
		m.height = msg.Height
		m.place()
	case tea.KeyPressMsg:
		switch k := msg.String(); k {
		case "up", "k", "shift+tab":
			m.sel = (m.sel + n - 1) % n
		case "down", "j", "tab":
			m.sel = (m.sel + 1) % n
		case "home":
			m.sel = 0
		case "end":
			m.sel = n - 1
		case "enter":
			return m.pick(m.sel, "")
		case "q", "Q", "esc", "ctrl+c":
			m.done = true
			return m, tea.Quit
		default:
			if len(k) == 1 && k[0] >= '1' && k[0] <= '9' && int(k[0]-'0') <= n {
				return m.pick(int(k[0]-'1'), "")
			}
			for _, x := range m.o.Keys {
				if strings.EqualFold(k, x.Key) && m.allowed(x, m.sel) {
					return m.pick(m.sel, x.Key)
				}
			}
		}
	case tea.MouseMotionMsg:
		if i, ok := m.at(msg.Y); ok {
			m.sel = i
		}
	case tea.MouseClickMsg:
		if i, ok := m.at(msg.Y); ok && msg.Button == tea.MouseLeft {
			return m.pick(i, "")
		}
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.sel = max(m.sel-1, 0)
		case tea.MouseWheelDown:
			m.sel = min(m.sel+1, n-1)
		}
	}
	return m, nil
}

// place works out the title's row: the menu starts at the cursor, unless the screen had to scroll to fit it.
func (m *model) place() {
	if !m.known {
		return
	}
	m.top = m.start
	if m.height > 0 && m.top+m.lines() > m.height {
		m.top = max(m.height-m.lines(), 0)
	}
}

func (m model) at(y int) (int, bool) {
	if !m.known {
		return 0, false
	}
	i := y - m.top - 2 // title, blank line, then the items
	return i, i >= 0 && i < len(m.o.Items)
}

func (m model) allowed(k Key, i int) bool { return k.Allowed == nil || k.Allowed(i) }

func (m model) pick(i int, key string) (tea.Model, tea.Cmd) {
	m.sel, m.done, m.result = i, true, &Result{Index: i, Key: key}
	return m, tea.Quit
}

func (m model) View() tea.View {
	if !m.ready || m.done {
		return tea.NewView("") // nothing before the cursor's row is known, and nothing left behind
	}
	w := 0
	for _, it := range m.o.Items {
		w = max(w, ansi.StringWidth(it.Label))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s✳ Claude%s  %s\n\n", orange, reset, m.o.Title)
	for i, it := range m.o.Items {
		label := it.Label + strings.Repeat(" ", w-ansi.StringWidth(it.Label))
		if i == m.sel {
			fmt.Fprintf(&b, "%s➤ %d. %s    %s%s\n", cyan, i+1, label, it.Detail, reset)
		} else {
			fmt.Fprintf(&b, "  %d. %s    %s%s%s\n", i+1, label, dim, it.Detail, reset)
		}
	}
	foot := []string{"↑↓", "Enter"}
	if n := min(len(m.o.Items), 9); n > 1 {
		foot = append(foot, fmt.Sprintf("1-%d", n))
	}
	for _, k := range m.o.Keys {
		if m.allowed(k, m.sel) {
			foot = append(foot, k.Hint)
		}
	}
	foot = append(foot, "Q Quit")
	fmt.Fprintf(&b, "\n%s%s%s", dim, strings.Join(foot, "  |  "), reset)
	v := tea.NewView(b.String())
	if m.known {
		v.MouseMode = tea.MouseModeAllMotion // hovering moves the selection, as in Claude Code's own menus
	}
	return v
}

// Menu shows the menu and returns the line chosen; ok is false for Q, Esc or Ctrl-C.
func Menu(o Options) (Result, bool, error) {
	return run(o, os.Stdin, os.Stdout)
}

func run(o Options, in io.Reader, out io.Writer) (Result, bool, error) {
	if len(o.Items) == 0 {
		return Result{}, false, nil
	}
	m := model{o: o, sel: min(max(o.Selected, 0), len(o.Items)-1)}
	final, err := tea.NewProgram(m, tea.WithInput(in), tea.WithOutput(out)).Run()
	if err != nil {
		return Result{}, false, err
	}
	if r := final.(model).result; r != nil {
		return *r, true, nil
	}
	return Result{}, false, nil
}
