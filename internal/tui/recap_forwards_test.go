package tui

import (
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestRecapLeavesTheForwardsCursorOut: the forwards view's command follows
// its cursor, so looking through :pf records no port-forward the user did
// not start, as the dashboard records nothing for its rows.
func TestRecapLeavesTheForwardsCursorOut(t *testing.T) {
	t.Parallel()

	mgr, _ := hungForwards(t, 2)
	m := newModel(tuitest.NewFakeClient(t), nil)
	m.forwardMgr = mgr
	m, _ = tuitest.Init(t, m)
	m, _ = tuitest.Drive(t, m, tuitest.Press(":"), tuitest.Type("pf"), tuitest.Enter())
	if got := m.current.Title(); got != viewForwards {
		t.Fatalf("view = %q, want %q", got, viewForwards)
	}
	m, _ = tuitest.Drive(t, m, tuitest.Press("j"), tuitest.Press("k"), tuitest.Press("j"))
	for _, line := range m.Recap() {
		if strings.Contains(line, "port-forward") {
			t.Fatalf("recap = %q, want no port-forward the user did not start", m.Recap())
		}
	}
}
