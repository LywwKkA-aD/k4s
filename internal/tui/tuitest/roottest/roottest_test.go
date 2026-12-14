package roottest_test

import (
	"os"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest/roottest"
)

func TestMain(m *testing.M) {
	tuitest.UseDriver(roottest.Driver())
	styles.SetCursorBlink(false)
	os.Exit(tuitest.Isolate(m))
}

// TestNewSettlesOnTheInjectedDriver: the dashboard a root from New lands
// on loads, its frames run out and nothing waits on wall time, so an
// Injected driver mounts it without reaching its guard.
func TestNewSettlesOnTheInjectedDriver(t *testing.T) {
	t.Parallel()

	m, _ := tuitest.Mount(t, roottest.New(tuitest.NewFakeClient(t), nil), 160, 40)
	if got := tuitest.HeaderView(m); got != "dashboard" {
		t.Fatalf("view = %q, want the dashboard\n%s", got, tuitest.Screen(m))
	}
}

// TestDriverWaitsForWorkButNotForStreams: the driver is Injected and lets
// only the log streams and the forwards Manager go unanswered.
func TestDriverWaitsForWorkButNotForStreams(t *testing.T) {
	t.Parallel()

	d := roottest.Driver()
	if !d.Injected || len(d.Waits) != len(roottest.Waits) {
		t.Fatalf("Driver() = %+v, want Injected with the Waits %v", d, roottest.Waits)
	}
}
