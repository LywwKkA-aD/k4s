package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// TestHintsLeadWithTheViewsKeys: the hint row is cut to the width, so the
// view's own keys come first, then ? help, then the global keys, which a
// narrow terminal loses first. ^c quit is in ? only.
func TestHintsLeadWithTheViewsKeys(t *testing.T) {
	t.Parallel()

	inDemo := []tea.Msg{views.NamespaceSelectedMsg{Namespace: tuitest.NamespaceDemo}}
	cases := []struct {
		name   string
		width  int
		input  []tea.Msg
		prefix string
		wants  []string
	}{
		{name: "pods at 80 columns", width: 80, input: colon("pods"), prefix: "enter describe  ·  l logs  ·  e exec"},
		{name: "describe at 80 columns", width: 80, input: []tea.Msg{views.DescribeRequestMsg{Kind: "pod", Namespace: tuitest.NamespaceDemo, Name: tuitest.PodWeb1}}, prefix: "↑↓/pgup/pgdn scroll  ·  / search"},
		{name: "pods at 120 columns", width: 120, input: inDemo, prefix: "enter describe", wants: []string{"w watch 5s", "? help"}},
		{name: "pods paused at 120 columns", width: 120, input: then(inDemo, tuitest.Keys("w")), prefix: "enter describe", wants: []string{"w paused"}},
		{name: "pods wide", width: wideW, input: colon("pods"), prefix: "enter describe", wants: []string{"r refresh  ·  ? help  ·  q home  ·  esc back  ·  : command  ·  y copy  ·  o yaml"}},
		{name: "dashboard wide", width: wideW, prefix: "tab/0-7 panel", wants: []string{"w watch 5s  ·  ? help  ·  q quit  ·  : command  ·  y copy  ·  o yaml"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clk := newClock()
			m, _ := tuitest.Mount(t, tui.New(tuitest.NewFakeClient(t), nil, tui.WithClock(clk.Now), instantFrames()), tc.width, screenH)
			m, _ = tuitest.Drive(t, m, tc.input...)
			clk.Advance(status.TTL) // w says what it did first
			hints := strings.TrimSpace(hintsRow(m))
			if !strings.HasPrefix(hints, tc.prefix) {
				t.Errorf("hints = %q, want them to start %q", hints, tc.prefix)
			}
			for _, w := range tc.wants {
				if !strings.Contains(hints, w) {
					t.Errorf("hints lack %q: %q", w, hints)
				}
			}
			if strings.Contains(hints, "^c") {
				t.Errorf("hints name ^c, which ? lists: %q", hints)
			}
		})
	}
}

// TestEscHintOnlyWhereEscActs: esc back is hinted where Esc does
// something, a previous view or a step the view takes back, and not on
// the dashboard's banner with nothing behind it, where Esc does nothing.
func TestEscHintOnlyWhereEscActs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input []tea.Msg
		shown bool
	}{
		{name: "dashboard banner, no history"},
		{name: "dashboard panel", input: tuitest.Keys("3"), shown: true},
		{name: "dashboard after a list", input: then(colon("pods"), colon("dashboard")), shown: true},
		{name: "pods", input: colon("pods"), shown: true},
		{name: "dashboard after q", input: then(colon("pods"), tuitest.Keys("q"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, _ := tuitest.Mount(t, tui.New(tuitest.NewFakeClient(t), nil, instantFrames()), wideW, screenH)
			m, _ = tuitest.Drive(t, m, tc.input...)
			hints := strings.TrimSpace(hintsRow(m))
			if got := strings.Contains(hints, "esc back"); got != tc.shown {
				t.Errorf("esc back hinted = %v, want %v: %q", got, tc.shown, hints)
			}
		})
	}
}
