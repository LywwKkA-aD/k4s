package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestStaleWarningStaysWithItsView: a warning about the view left behind
// does not show over the next one: o on the jobs row warns, o on a pod
// row then opens its YAML with the hints, not that warning.
func TestStaleWarningStaysWithItsView(t *testing.T) {
	t.Parallel()

	c := tuitest.NewFakeClient(t)
	m, _ := tuitest.Mount(t, tui.New(c, nil, instantFrames(), answeredWith(t, c, crashRow)), screenW, screenH)
	m, _ = tuitest.Drive(t, m, tuitest.Keys("4", "down", "o")...)
	if got := statusRow(footer(m)); !strings.HasPrefix(got, "no single object") {
		t.Fatalf("status row = %q, want the warning", got)
	}
	m, _ = tuitest.Drive(t, m, tuitest.Keys("3", "down", "o")...)
	requireView(t, m, "pod · crash-0 · yaml")
	if got := statusRow(footer(m)); !strings.Contains(got, "? help") {
		t.Errorf("status row in the YAML view = %q, want the hints", got)
	}
}

// TestOOnTheDashboard: o on a dashboard row of an object opens its YAML;
// on a panel, which stands for a list, the root says there is no row, and
// on a row of many objects that there is no single one.
func TestOOnTheDashboard(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		keys   []tea.Msg
		view   string
		cmd    string
		status string
	}{
		{
			name: "a pod row", keys: tuitest.Keys("3", "down", "o"),
			view: "pod · crash-0 · yaml", cmd: "kubectl get pod crash-0 -n demo -o yaml",
		},
		{name: "the pods panel", keys: tuitest.Keys("3", "o"), view: "dashboard", status: "△ no row selected\n"},
		{
			name: "the jobs row, which stands for many", keys: tuitest.Keys("4", "down", "o"), view: "dashboard",
			status: "△ no single object for this row · y copies its command\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := tuitest.NewFakeClient(t)
			m, _ := tuitest.Mount(t, tui.New(c, nil, instantFrames(), answeredWith(t, c, crashRow)), screenW, screenH)
			m, _ = tuitest.Drive(t, m, tc.keys...)
			if got := viewName(m); !strings.HasPrefix(got, tc.view) {
				t.Fatalf("view = %q, want %q\n%s", got, tc.view, tuitest.Screen(m))
			}
			if tc.status != "" {
				if got := footer(m); !strings.Contains(got, tc.status) {
					t.Errorf("footer = %q, want %q", got, tc.status)
				}
				return
			}
			requireScreen(t, m, "apiVersion:", "kind: Pod", "name: "+tuitest.PodCrash)
			if got := kubectlRow(m); got != tc.cmd {
				t.Errorf("footer command = %q, want %q", got, tc.cmd)
			}
		})
	}
}
