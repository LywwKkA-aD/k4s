package forwards_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/forwards"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestWithCursorOnShowsTheRow: a forward that sorts below the first
// screen is scrolled into view when the root puts the cursor on it, so
// the row the footer names is the row the user sees selected.
func TestWithCursorOnShowsTheRow(t *testing.T) {
	fwds := make([]forwards.Forward, 0, 30)
	for i := range 30 {
		fwds = append(fwds, forward("pod", fmt.Sprintf("p%02d", i), uint16(18100+i), 80))
	}
	m := mounted(t, newManager(t, fwds...))
	m, _ = tuitest.Drive(t, m, tuitest.Resize(width, 12))
	last := fwds[len(fwds)-1]
	m = m.WithCursorOn(last.ID)
	if got := m.Command().String(); !strings.Contains(got, "pod/"+last.Name) {
		t.Fatalf("Command = %q, want %s's", got, last.Name)
	}
	if screen := tuitest.Screen(m); !strings.Contains(screen, last.Name) {
		t.Errorf("the selected forward %s is off screen:\n%s", last.Name, screen)
	}
}
