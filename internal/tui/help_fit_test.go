package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// Rows of the help popup that tell which of its pages is shown.
const (
	helpTitle    = "help   ? / Esc close"
	tmuxNote     = "in tmux: set -g set-clipboard on"
	yamlRow      = "o       YAML of the selected object"
	globalRow    = "global  q quit  ^c quit  esc back  : command  o yaml  y copy"
	globalRowOff = "global  q home  ^c quit  esc back  : command  o yaml  y copy"
	commandsRow  = ": home pods ns deploy svc events nodes ctx top pf"
	commandsFull = ":ns <name>"
	dashMap      = "dashboard map"
	mapNote      = "view: dashboard · a larger terminal shows its map"
)

// TestHelpFitsTheBody: the popup does not scroll, so it is always whole
// on the body, its border and its title row with the close hint. Where
// the body is short it loses, in this order: the commands down to one
// row, the view's map (the view's title then says a larger terminal
// shows it), the tmux note, the global keys down to one row, the blank
// rows and the commands row. The view's own keys stay, every dashboard
// key among them; a body too short even then cuts them inside the
// border.
func TestHelpFitsTheBody(t *testing.T) {
	t.Parallel()

	dashboardKeys := []string{
		"view: dashboard", "tab/shift+tab  next / previous panel", "0-7            jump to a panel",
		"z              zoom the panel", "l              logs of a pod", "s              sort top pods",
		"w              watch on or off · every 5s", "esc            leave the zoom, then the row, the panel",
	}
	podsKeys := []string{"view: pods", "describe", "port-forward", "/      filter", "r      refresh"}
	cases := []struct {
		view          string
		input         []tea.Msg
		width, height int
		wants, nots   []string
	}{
		{
			view: "dashboard", width: 80, height: 70,
			wants: append([]string{yamlRow, tmuxNote, dashMap, ":pods", commandsFull}, dashboardKeys...),
			nots:  []string{mapNote},
		},
		{
			view: "dashboard", width: 80, height: 46,
			wants: append([]string{yamlRow, tmuxNote, dashMap, commandsRow}, dashboardKeys...),
			nots:  []string{commandsFull, mapNote},
		},
		{
			view: "dashboard", width: 120, height: 40,
			wants: append([]string{yamlRow, tmuxNote, commandsRow, mapNote}, dashboardKeys...),
			nots:  []string{dashMap, commandsFull},
		},
		{
			view: "dashboard", width: 80, height: 30,
			wants: append([]string{globalRow, commandsRow, mapNote}, dashboardKeys...),
			nots:  []string{yamlRow, tmuxNote, dashMap, commandsFull},
		},
		{
			view: "dashboard", width: 80, height: 24,
			wants: append([]string{globalRow, mapNote}, dashboardKeys...),
			nots:  []string{yamlRow, tmuxNote, dashMap, commandsFull, commandsRow, "…"},
		},
		{
			view: "pods", input: colon("pods"), width: 80, height: 46,
			wants: append([]string{yamlRow, tmuxNote, ":pods", commandsFull}, podsKeys...),
		},
		{
			view: "pods", input: colon("pods"), width: 80, height: 30,
			wants: append([]string{yamlRow, commandsRow}, podsKeys...),
			nots:  []string{tmuxNote, commandsFull},
		},
		{
			view: "pods", input: colon("pods"), width: 80, height: 24,
			wants: append([]string{globalRowOff, commandsRow}, podsKeys...),
			nots:  []string{yamlRow, tmuxNote, commandsFull},
		},
		{
			// Seven keys of its own leave no room for the commands row:
			// the popup is cut inside its border.
			view: "pods", input: colon("pods"), width: 60, height: 20,
			wants: []string{"view: pods", "describe", "…"},
			nots:  []string{commandsRow},
		},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s %dx%d", tc.view, tc.width, tc.height), func(t *testing.T) {
			t.Parallel()
			m, _ := tuitest.Mount(t, tui.New(tuitest.NewFakeClient(t), nil, instantFrames()), tc.width, tc.height)
			m, _ = tuitest.Drive(t, m, tc.input...)
			m, _ = tuitest.Drive(t, m, tuitest.Press("?"))
			requireView(t, m, tc.view)
			requireWholePopup(t, m)
			requireScreen(t, m, tc.wants...)
			refuteScreen(t, m, tc.nots...)
		})
	}
}

// requireWholePopup fails unless the popup's top border, its title row
// and its bottom border are all on the screen, in that order.
func requireWholePopup(t *testing.T, m tui.Model) {
	t.Helper()
	screen := tuitest.Screen(m)
	top, title, bottom := -1, -1, -1
	for i, l := range strings.Split(screen, "\n") {
		s := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(s, "╭") && strings.HasSuffix(s, "╮"):
			top = i
		case strings.Contains(s, helpTitle):
			title = i
		case strings.HasPrefix(s, "╰") && strings.HasSuffix(s, "╯"):
			bottom = i
		}
	}
	if top < 0 || title < top || bottom < title {
		t.Fatalf("the popup is not whole (top %d, title %d, bottom %d):\n%s", top, title, bottom, screen)
	}
}

// TestHelpRefitsOnResize: help open while the terminal is resized picks
// the page that fits the new body, in both directions.
func TestHelpRefitsOnResize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		from, to    int
		wants, nots []string
	}{
		{name: "shrinks", from: 70, to: 24, wants: []string{mapNote}, nots: []string{commandsFull, dashMap}},
		{name: "grows", from: 24, to: 70, wants: []string{commandsFull, dashMap}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, _ := tuitest.Mount(t, tui.New(tuitest.NewFakeClient(t), nil, instantFrames()), 80, tc.from)
			m, _ = tuitest.Drive(t, m, tuitest.Press("?"), tea.WindowSizeMsg{Width: 80, Height: tc.to})
			requireWholePopup(t, m)
			requireScreen(t, m, tc.wants...)
			refuteScreen(t, m, tc.nots...)
		})
	}
}
