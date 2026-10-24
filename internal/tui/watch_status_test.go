package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestWatchKeySaysWhatItDid: w answers on the status row in every view
// that has it, since a narrow terminal cuts its hint: paused, or on with
// the interval the poller waits.
func TestWatchKeySaysWhatItDid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input []tea.Msg
	}{
		{name: "dashboard"},
		{name: "pods", input: colon("pods")},
		{name: "deployments", input: colon("deploy")},
		{name: "services", input: colon("svc")},
		{name: "namespaces", input: colon("ns")},
		{name: "events", input: colon("ev")},
		{name: "nodes", input: colon("no")},
		{name: "top", input: colon("top")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, _ := tuitest.Drive(t, started(t, tuitest.NewFakeClient(t)), tc.input...)
			m, _ = tuitest.Drive(t, m, tuitest.Press("w"))
			if got := statusRow(footer(m)); got != "watch paused" {
				t.Errorf("status after w = %q, want watch paused", got)
			}
			m, _ = tuitest.Drive(t, m, tuitest.Press("w"))
			if got := statusRow(footer(m)); got != "watch on · every 5s" {
				t.Errorf("status after w again = %q, want watch on · every 5s", got)
			}
		})
	}
}
