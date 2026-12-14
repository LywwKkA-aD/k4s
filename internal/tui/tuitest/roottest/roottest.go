// Package roottest builds the root model for the tests of the view
// packages, on the clocks a tuitest.Driver{Injected: true} needs: such a
// driver waits for every Cmd, so none may wait on wall time. The root's
// own tests cannot import it (it imports the root) and build theirs the
// same way.
package roottest

import (
	"time"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/tui"
	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/dashboard"
)

// Waits are the files of the Cmds a root model runs that wait on events
// from outside it: a log stream's next lines and the forwards Manager's
// next change. An Injected driver gives them its CmdTimeout and waits for
// every other Cmd.
var Waits = []string{"views/logs/session.go", "views/forwards/forwards.go"}

// Driver is the Injected driver of a test binary whose root models come
// from New: it waits for every Cmd but the Waits.
func Driver() tuitest.Driver {
	return tuitest.Driver{Injected: true, Waits: Waits}
}

// New is tui.New with the root's timers (the status expiry, the version
// retries and the refresh ticks of the views it builds) on a manual clock
// nobody fires, as the default driver used to skip them, and the
// dashboard's motion frames on asynctest.Instant. opts come after these,
// so a test may pass its own tui.WithTicker.
func New(c *k8s.Client, loadErr error, opts ...tui.Option) tui.Model {
	all := make([]tui.Option, 0, 2+len(opts))
	all = append(all,
		tui.WithTicker(asynctest.NewClock(time.Now())),
		tui.WithDashboardOptions(dashboard.WithFrames(asynctest.Instant{})),
	)
	return tui.New(c, loadErr, append(all, opts...)...)
}
