package tui_test

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/cli"
	"github.com/LywwKkA-aD/k4s/internal/tui"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestStatusCanIIsDecorated: k4s started with --kubeconfig and a list
// that falls back from every namespace. The status names the can-i, and
// the footer's command row shows it with --kubeconfig, as y copies it:
// pasted into the shell that started k4s, a bare can-i would ask the
// default kubeconfig instead and answer yes.
func TestStatusCanIIsDecorated(t *testing.T) {
	t.Parallel()

	const want = tuitest.Pinned + " auth can-i list pods -A"
	var asked atomic.Int32
	c := clusterWideDenied(t, "pods", &asked)
	c.KubeconfigPaths = []string{tuitest.PinnedKubeconfig}
	m, _ := tuitest.Mount(t, tui.New(c, nil, tui.WithFlags(cli.Options{Kubeconfig: tuitest.PinnedKubeconfig}), instantFrames()), screenW, screenH)
	m, _ = tuitest.Drive(t, m, colon("pods")...)

	footer := tuitest.Footer(m)
	if !strings.Contains(footer, "cluster-wide list forbidden; showing demo · "+stale.CopyCanI) {
		t.Errorf("status row lacks the fallback:\n%s", footer)
	}
	if got := commandRow(m); got != want {
		t.Errorf("command row = %q, want %q", got, want)
	}
	_, out := tuitest.Drive(t, m, tuitest.Press("y"))
	if got, ok := tuitest.Clipboard(out); !ok || got != want {
		t.Errorf("y copied %q (%v), want %q", got, ok, want)
	}
}
