package tuitest

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
)

// The widths CheckListLayout draws a list at: from the narrowest screen
// the chrome lays out to a very wide one.
const (
	MinListWidth = 40
	MaxListWidth = 250
)

// midListStep spaces the widths the cursor is checked at mid-list.
const midListStep = 7

// CheckListLayout checks the table of the list view m, mounted with its
// rows listed, at height lines of body: at every width from MinListWidth
// to MaxListWidth no line is wider than the screen, every row is one
// screen line, as many rows show as the body holds, and the row under the
// cursor is on screen. At a few widths the cursor walks from the first
// row to the last; it is checked mid-list across the widths, on the last
// row at every width, and through a body that shrinks and grows back.
//
// ids tell the rows apart, in table order: each is text its row draws at
// every width (a short name, the suffix of a pod name), and none holds
// another. There are more of them than the body has lines.
func CheckListLayout[M Model[R], R any](t *testing.T, m M, height int, ids []string) {
	t.Helper()
	for _, width := range []int{MinListWidth, 80, 120, MaxListWidth} {
		m, _ = Drive(t, m, Resize(width, height), Press("home"))
		for i := range ids {
			if i > 0 {
				m, _ = Drive(t, m, Press("down"))
			}
			CheckListFrame(t, m, width, height, ids, i)
		}
	}
	mid := len(ids) / 2
	m, _ = Drive(t, m, Press("home"))
	m, _ = Drive(t, m, repeat("down", mid)...)
	for width := MinListWidth; width <= MaxListWidth; width += midListStep {
		m, _ = Drive(t, m, Resize(width, height))
		CheckListFrame(t, m, width, height, ids, mid)
	}
	last := len(ids) - 1
	m, _ = Drive(t, m, Press("end"))
	for width := MinListWidth; width <= MaxListWidth; width++ {
		m, _ = Drive(t, m, Resize(width, height))
		CheckListFrame(t, m, width, height, ids, last)
	}
	for _, h := range []int{height / 2, height} {
		m, _ = Drive(t, m, Resize(80, h))
		CheckListFrame(t, m, 80, h, ids, last)
	}
}

// CheckListFrame checks one frame of the list view v, drawn at width and
// height, whose cursor is on ids[cursor]: as CheckListLayout does at each
// step.
func CheckListFrame(t *testing.T, v any, width, height int, ids []string, cursor int) {
	t.Helper()
	frame := Frame(v)
	lines := strings.Split(Strip(frame), "\n")
	if len(lines) > height {
		t.Fatalf("%d wide: %d lines in a body of %d:\n%s", width, len(lines), height, Strip(frame))
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > width {
			t.Fatalf("%d wide: a line is %d wide: %q", width, w, l)
		}
	}
	rule := headerRule(lines)
	if rule < 0 {
		t.Fatalf("%d wide: no table header:\n%s", width, Strip(frame))
	}
	first, shown, selected, err := tableRows(strings.Split(frame, "\n")[rule+1:], lines[rule+1:], ids)
	if err != nil {
		t.Fatalf("%d wide: %v:\n%s", width, err, Strip(frame))
	}
	if want := min(len(ids), height-rule-1); shown != want {
		t.Fatalf("%d wide: %d rows on screen from row %d, want %d:\n%s", width, shown, first, want, Strip(frame))
	}
	if selected != cursor {
		t.Fatalf("%d wide: the selected row is %d, want %d (%s) on screen:\n%s", width, selected, cursor, ids[cursor], Strip(frame))
	}
}

// tableRows reads the lines under a table's header, raw and stripped: the
// first row shown, how many rows show and which one is selected. Each
// line that is not blank must be one row, in order after the first, and
// exactly one must be selected.
func tableRows(raw, lines, ids []string) (first, shown, selected int, err error) {
	sel := selectedPrefix()
	if sel == "" {
		return 0, 0, 0, fmt.Errorf("the selected row style draws no escape to find it by")
	}
	first, selected = -1, -1
	for j, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		k := idOf(l, ids)
		switch {
		case k < 0:
			return 0, 0, 0, fmt.Errorf("line %q is not one row", l)
		case first < 0:
			first = k
		case k != first+shown:
			return 0, 0, 0, fmt.Errorf("rows out of order at %q", l)
		}
		shown++
		if !strings.Contains(raw[j], sel) {
			continue
		}
		if selected >= 0 {
			return 0, 0, 0, fmt.Errorf("rows %d and %d are both selected", selected, k)
		}
		selected = k
	}
	return first, shown, selected, nil
}

// headerRule is the index of the rule under the table's titles, -1 when
// there is none.
func headerRule(lines []string) int {
	for i, l := range lines {
		if s := strings.TrimSpace(l); s != "" && strings.Trim(s, "─") == "" {
			return i
		}
	}
	return -1
}

// idOf is the index of the one id line holds, -1 for none or several.
func idOf(line string, ids []string) int {
	at := -1
	for i, id := range ids {
		if !strings.Contains(line, id) {
			continue
		}
		if at >= 0 {
			return -1
		}
		at = i
	}
	return at
}

// selectedPrefix is the escape sequence a table's selected row starts with.
func selectedPrefix() string {
	s := styles.Table().Selected.Render("x")
	prefix, _, _ := strings.Cut(s, "x")
	return prefix
}

// repeat is n presses of key.
func repeat(key string, n int) []tea.Msg {
	out := make([]tea.Msg, 0, n)
	for range n {
		out = append(out, Press(key))
	}
	return out
}
