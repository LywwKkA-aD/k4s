package contexts_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/contexts"
)

// bodyHeight is the body of an 80x24 terminal.
const bodyHeight = 18

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every context
// is one screen line, the table fits the screen and the cursor row shows.
// The names are cloud ARNs that differ at the end, which a middle cut
// keeps.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 30)
	ids := make([]string, 0, 30)
	for i := range 30 {
		tail := []string{"dev", "staging-" + strings.Repeat("x", 40), "prod"}[i%3]
		names = append(names, fmt.Sprintf("arn:aws:eks:eu-west-1:123456789012:cluster/c%02d-%s-k%02d", i, tail, i))
		ids = append(ids, fmt.Sprintf("-k%02d", i))
	}
	path := filepath.Join(t.TempDir(), "config")
	writeContexts(t, path, names...)
	m := contexts.New(names[0], k8s.Source{Paths: []string{path}, Origin: k8s.OriginFlag}, contexts.WithTicker(asynctest.Instant{}))
	m, _ = tuitest.Mount(t, m, 120, bodyHeight)
	tuitest.CheckListLayout(t, m, bodyHeight, ids)
}
