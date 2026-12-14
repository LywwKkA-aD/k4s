package forwards_test

import (
	"os"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// waits are the files of the Cmds that wait on the Manager's next change:
// an Injected driver gives them its CmdTimeout and skips them when idle.
var waits = []string{"views/forwards/forwards.go"}

// TestMain drives every test in the package (internal and external test
// files share the binary) with an Injected driver, which waits for every
// Cmd but the change waits instead of dropping one still running after
// 250ms. The views driven here age their tunnel errors on manual clocks
// (WithTicker), so no other Cmd waits on wall time.
func TestMain(m *testing.M) {
	tuitest.UseDriver(tuitest.Driver{Injected: true, Waits: waits})
	os.Exit(m.Run())
}
