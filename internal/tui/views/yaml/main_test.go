package yaml_test

import (
	"os"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestMain drives every test with an Injected driver, which waits for
// every Cmd instead of dropping one still running after 250ms: the view
// arms no timer, so each Cmd is a fetch whose reply must not be lost.
func TestMain(m *testing.M) {
	tuitest.UseDriver(tuitest.Driver{Injected: true})
	os.Exit(m.Run())
}
