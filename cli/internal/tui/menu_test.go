package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func send(m model, msgs ...tea.Msg) model {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(model)
	}
	return m
}

func menu() model {
	return model{o: Options{
		Title: "choose an account",
		Items: []Item{{"Rafael", "Max"}, {"Engineer 1", "Ultra"}, {"Ask each time", ""}},
		Keys:  []Key{{Key: "f", Hint: "F always in this folder", Allowed: func(i int) bool { return i < 2 }}},
	}}
}

func TestKeys(t *testing.T) {
	m := send(menu(), tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.result == nil || m.result.Index != 1 || m.result.Key != "" {
		t.Fatalf("down, enter: %+v", m.result)
	}
	if m := send(menu(), tea.KeyPressMsg{Code: '3', Text: "3"}); m.result == nil || m.result.Index != 2 {
		t.Fatalf("number 3: %+v", m.result)
	}
	if m := send(menu(), tea.KeyPressMsg{Code: tea.KeyUp}); m.sel != 2 {
		t.Fatalf("up from the first line wraps to the last: %d", m.sel)
	}
	if m := send(menu(), tea.KeyPressMsg{Code: 'f', Text: "f"}); m.result == nil || m.result.Key != "f" {
		t.Fatalf("f: %+v", m.result)
	}
	// F isn't offered on "Ask each time"
	if m := send(menu(), tea.KeyPressMsg{Code: tea.KeyEnd}, tea.KeyPressMsg{Code: 'f', Text: "f"}); m.result != nil {
		t.Fatalf("f on a line that doesn't take it: %+v", m.result)
	}
	if m := send(menu(), tea.KeyPressMsg{Code: tea.KeyEscape}); !m.done || m.result != nil {
		t.Fatalf("esc quits with nothing chosen")
	}
}

func TestMouse(t *testing.T) {
	// the cursor was on row 9: title on 9, blank on 10, items on 11, 12, 13
	m := send(menu(), tea.CursorPositionMsg{Y: 9}, tea.WindowSizeMsg{Width: 80, Height: 40})
	if m = send(m, tea.MouseMotionMsg{X: 4, Y: 12}); m.sel != 1 {
		t.Fatalf("hover on row 12 selects the second line: %d", m.sel)
	}
	if m := send(m, tea.MouseClickMsg{X: 4, Y: 13, Button: tea.MouseLeft}); m.result == nil || m.result.Index != 2 {
		t.Fatalf("click on row 13: %+v", m.result)
	}
	if m := send(m, tea.MouseClickMsg{X: 4, Y: 9, Button: tea.MouseLeft}); m.result != nil {
		t.Fatalf("a click on the title chooses nothing")
	}
	// near the bottom the screen scrolls to fit the 7 lines: the title ends on row 24-7 = 17
	m = send(menu(), tea.CursorPositionMsg{Y: 22}, tea.WindowSizeMsg{Width: 80, Height: 24})
	if m := send(m, tea.MouseClickMsg{X: 4, Y: 19, Button: tea.MouseLeft}); m.result == nil || m.result.Index != 0 {
		t.Fatalf("click after scrolling: %+v (top %d)", m.result, m.top)
	}
	// a terminal that never says where its cursor is: keys only
	m = send(menu(), waited{})
	if m = send(m, tea.MouseClickMsg{X: 4, Y: 12, Button: tea.MouseLeft}); m.result != nil || !m.ready {
		t.Fatalf("no mouse without the cursor's row")
	}
}

func TestView(t *testing.T) {
	if v := menu().View(); v.Content != "" {
		t.Fatal("nothing is drawn before the cursor's row is known")
	}
	m := send(menu(), tea.CursorPositionMsg{Y: 0})
	v := m.View().Content
	for _, want := range []string{"✳ Claude", "choose an account", "➤ 1. Rafael", "2. Engineer 1", "1-3", "F always in this folder", "Q Quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Error("mouse is on once the cursor's row is known")
	}
	if send(m, tea.KeyPressMsg{Code: tea.KeyEnter}).View().Content != "" {
		t.Error("the menu is erased once done")
	}
}
