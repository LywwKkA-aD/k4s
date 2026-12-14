package forwards_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"

	"github.com/LywwKkA-aD/k4s/internal/forwards"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	forwardsview "github.com/LywwKkA-aD/k4s/internal/tui/views/forwards"
)

// bodyHeight is the body of an 80x24 terminal.
const bodyHeight = 18

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every forward is
// one screen line, the selected one included, the table fits the screen
// and the cursor row shows. The pod names differ at the end, which a
// middle cut keeps.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	mids := []string{"web", "local-path-provisioner-77b9867795", "api", strings.Repeat("x", 60)}
	fwds := make([]forwards.Forward, 0, 30)
	ids := make([]string, 0, 30)
	for i := range 30 {
		name := fmt.Sprintf("a%02d-%s-f%02d", i, mids[i%len(mids)], i)
		fwds = append(fwds, forward("pod", name, uint16(20000+i), 8443))
		ids = append(ids, fmt.Sprintf("-f%02d", i))
	}
	m, _ := tuitest.Mount(t, forwardsview.New(newManager(t, fwds...), forwardsview.WithTicker(asynctest.NewClock(time.Now()))), 120, bodyHeight)
	t.Cleanup(func() { _ = m.Close() })
	tuitest.CheckListLayout(t, m, bodyHeight, ids)
}
