package deployments_test

import (
	"os"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest/roottest"
)

// TestMain keeps the root model these tests drive away from the
// developer's machine: no saved port-forward opens the restore popup and
// no real kubeconfig is read.
//
// Every test is driven with an Injected driver, which waits for every Cmd
// instead of dropping one still running after 250ms, so a reply slow to
// be scheduled is never lost. No Cmd may then wait on wall time: each view
// arms its timers on a manual clock (WithClock), the root models come from
// roottest.New, and the text inputs' cursors do not blink.
func TestMain(m *testing.M) {
	tuitest.UseDriver(roottest.Driver())
	styles.SetCursorBlink(false)
	os.Exit(tuitest.Isolate(m))
}
