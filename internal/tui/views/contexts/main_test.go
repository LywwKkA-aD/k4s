package contexts_test

import (
	"os"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest/roottest"
)

// TestMain points KUBECONFIG at a generated file with the contexts alpha
// (current) and beta, so the picker never reads the developer's own, and
// XDG_STATE_HOME at an empty directory so the root model the flow tests
// drive finds no saved port-forwards.
//
// Every test is driven with an Injected driver, which waits for every Cmd
// instead of dropping one still running after 250ms, so a read slow to be
// scheduled is never lost. The pickers built here arm their load delay on
// asynctest.Instant, the root models come from roottest.New, and the text
// inputs' cursors do not blink.
func TestMain(m *testing.M) {
	tuitest.UseDriver(roottest.Driver())
	styles.SetCursorBlink(false)
	os.Exit(tuitest.Isolate(m, alpha, beta))
}
