package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/dashboard"
)

// Contexts in the kubeconfig TestMain writes. The first is current;
// "other" is what the footer goldens switch to.
const (
	testContextAlpha = "alpha"
	testContextBeta  = "beta"
	testContextOther = "other"
)

// TestMain isolates every test in this package (internal and external
// test files share the binary) from the user's real $HOME:
//
//   - XDG_STATE_HOME points at a throwaway directory. Without it, New()
//     loads ~/.local/state/k4s/portforwards.json from the developer's
//     machine and may open the restore popup unbidden, which would break
//     tests that assume a clean start.
//   - KUBECONFIG points at a generated file with the contexts alpha, beta
//     and other, so the contexts view and the context switch never read
//     the developer's clusters.
//
// Tests that need their own state directory use t.Setenv and do not run in
// parallel.
//
// Every test is driven with an Injected driver, which waits for every Cmd
// but the eventWaits instead of skipping one still running after 250ms: a
// reply slow to be scheduled is never lost. So no Cmd may wait on wall
// time: the models are built by newModel and newRoot, whose timers are on
// manual clocks, and the text inputs' cursors do not blink.
func TestMain(m *testing.M) {
	if code, ok := playFakeKubectl(); ok {
		os.Exit(code)
	}
	tuitest.UseDriver(tuitest.Driver{Injected: true, Waits: eventWaits})
	styles.SetCursorBlink(false)
	os.Exit(runIsolated(m))
}

// eventWaits are the files of the Cmds that wait on events from outside
// the model: a log stream's next lines and the forwards Manager's next
// change. Every other Cmd is waited for.
var eventWaits = []string{"views/logs/session.go", "views/forwards/forwards.go"}

// instantFrames feeds the dashboard's motion frames as soon as they are
// armed, in the order tea.Tick would: the driver would wait 50ms for each.
func instantFrames() Option {
	return WithDashboardOptions(dashboard.WithFrames(asynctest.Instant{}))
}

// newModel is New on the clocks every test here runs on: the root's
// timers on a manual clock nobody fires, as the driver used to skip them,
// and the dashboard's frames on asynctest.Instant.
func newModel(c *k8s.Client, loadErr error, opts ...Option) Model {
	return New(c, loadErr, append([]Option{WithTicker(asynctest.NewClock(time.Now())), instantFrames()}, opts...)...)
}

func runIsolated(m *testing.M) int {
	tmp, err := os.MkdirTemp("", "k4s-tui-test-*")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state")); err != nil {
		panic(err)
	}
	kubeconfig, err := tuitest.WriteKubeconfig(tmp, testContextAlpha, testContextAlpha, testContextBeta, testContextOther)
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("KUBECONFIG", kubeconfig); err != nil {
		panic(err)
	}
	return m.Run()
}
