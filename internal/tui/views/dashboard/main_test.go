package dashboard_test

import (
	"os"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestMain drives every test in the package (internal and external test
// files share the binary) with an Injected driver. Each dashboard here
// arms its refresh ticks and motion frames on asynctest clocks, so no Cmd
// waits on wall time: the default driver's 250ms cut could only lose a
// refresh that was slow to be scheduled, which freezes the poll clock and
// leaves the spinner running.
func TestMain(m *testing.M) {
	tuitest.UseDriver(tuitest.Driver{Injected: true})
	os.Exit(m.Run())
}
