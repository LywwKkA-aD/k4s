package events_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/k8s/k8stest"
	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/events"
)

// restricted is a client whose only grant is a Role in demo, with
// contextNS as the namespace its kubeconfig context sets.
func restricted(contextNS string) *k8s.Client {
	c, cs := k8stest.NewFakeClient(fixture()...)
	k8stest.RestrictToNamespace(cs, demo)
	c.ContextNamespace = contextNS
	return c
}

// requireAbout fails unless msgs hold a status at level reading text about
// the command canI.
func requireAbout(t *testing.T, msgs []tea.Msg, level status.Level, text, canI string) {
	t.Helper()
	for _, s := range tuitest.Statuses(msgs) {
		if s.Level == level && s.Text == text && s.Cmd.String() == canI {
			return
		}
	}
	t.Fatalf("want status %v %q about %q among:\n%s", level, text, canI, tuitest.Describe(msgs))
}

// TestForbiddenClusterWideFallsBackToTheContextNamespace (M4.3): -A is
// forbidden and the context names a namespace, so the view lists that one
// and says why, about the can-i the root decorates.
func TestForbiddenClusterWideFallsBackToTheContextNamespace(t *testing.T) {
	t.Parallel()

	m, out := mounted(t, restricted(demo), "")
	requireAbout(t, out, status.Warn, "cluster-wide list forbidden; showing demo · "+stale.CopyCanI, "kubectl auth can-i list events -A")
	got := rows(m)
	if len(got) != 3 || !strings.Contains(got[0], "BackOff") {
		t.Errorf("rows after the fallback:\n%s", strings.Join(got, "\n"))
	}
	if strings.Contains(strings.Join(screenLines(m), "\n"), "NAMESPACE") {
		t.Error("a one-namespace list shows the NAMESPACE column")
	}
	if !strings.Contains(tuitest.Screen(m), "namespace demo: cluster-wide list forbidden") {
		t.Errorf("no note above the rows:\n%s", tuitest.Screen(m))
	}
	if c := m.Command().String(); c != "kubectl events -n demo" {
		t.Errorf("Command = %q", c)
	}
}

// TestForbiddenWithoutAFallback: the status names the refusal and is about
// its can-i; the body spells the can-i out decorated for the session.
func TestForbiddenWithoutAFallback(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		contextNS string
		namespace string
		lead      string
		canI      string
	}{
		{
			name: "cluster-wide, no context namespace",
			lead: "forbidden: list events in all namespaces · :ns <name> picks one · ",
			canI: "auth can-i list events -A",
		},
		{
			name: "another namespace", contextNS: demo, namespace: "other",
			lead: "forbidden: list events in other · ",
			canI: "auth can-i list events -n other",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := events.New(restricted(tc.contextNS), tc.namespace, events.WithClock(asynctest.NewClock(epoch)), events.WithSession(tuitest.PinnedSession()))
			m, out := tuitest.Mount(t, v, width, height)
			requireAbout(t, out, status.Error, tc.lead+stale.CopyCanI, "kubectl "+tc.canI)
			screen := strings.Join(strings.Fields(tuitest.Screen(m)), " ")
			body := "events unavailable: " + tc.lead + tuitest.Pinned + " " + tc.canI
			if !strings.Contains(screen, body) || !strings.Contains(screen, "is forbidden") {
				t.Errorf("body lacks %q:\n%s", body, tuitest.Screen(m))
			}
		})
	}
}
