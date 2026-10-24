package kubectltest

import (
	"slices"
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
)

// Item is one distinct command k4s shows and the places that show it.
type Item struct {
	Cmd     kubectl.Cmd
	Sources []string
	// Skip says why the command is shown but not run; Fails is the stderr
	// of a documented failure. At most one is set.
	Skip  string
	Fails string
}

// Shown collects the commands of a test run, each once, in the order they
// were first added. The zero value is ready to use.
type Shown struct {
	items []Item
	index map[string]int
}

// Add records c as shown by source, to be run. A zero c fails t: the
// source shows an empty footer where it should show a command.
func (s *Shown) Add(t testing.TB, source string, c kubectl.Cmd) {
	t.Helper()
	s.add(t, source, Item{Cmd: c})
}

// AddSkip records c as shown by source but not run, for why.
func (s *Shown) AddSkip(t testing.TB, source string, c kubectl.Cmd, why string) {
	t.Helper()
	s.add(t, source, Item{Cmd: c, Skip: why})
}

// AddFailing records c as shown by source and expected to fail with
// stderr containing want (see Gate.RunFails).
func (s *Shown) AddFailing(t testing.TB, source string, c kubectl.Cmd, want string) {
	t.Helper()
	s.add(t, source, Item{Cmd: c, Fails: want})
}

func (s *Shown) add(t testing.TB, source string, it Item) {
	t.Helper()
	if it.Cmd.IsZero() {
		t.Errorf("%s shows no command", source)
		return
	}
	key := it.Cmd.Display()
	if i, ok := s.index[key]; ok {
		s.items[i].Sources = append(slices.Clone(s.items[i].Sources), source)
		return
	}
	if s.index == nil {
		s.index = map[string]int{}
	}
	it.Sources = []string{source}
	s.index[key] = len(s.items)
	s.items = append(s.items, it)
}

// Items returns the commands collected so far, in a fresh slice.
func (s *Shown) Items() []Item { return slices.Clone(s.items) }

// Len is the number of distinct commands.
func (s *Shown) Len() int { return len(s.items) }

// RunAll runs every item through g in a parallel subtest of its own named
// after the command: Run, RunFails or Skip as the item says. It logs how
// many were run, documented to fail and skipped.
func (g *Gate) RunAll(t *testing.T, s *Shown) {
	t.Helper()
	var run, failing, skipped int
	for _, it := range s.Items() {
		switch {
		case it.Skip != "":
			skipped++
		case it.Fails != "":
			failing++
		default:
			run++
		}
		t.Run(it.Cmd.Display(), func(t *testing.T) {
			t.Parallel()
			t.Logf("shown by %s", strings.Join(it.Sources, ", "))
			switch {
			case it.Skip != "":
				g.Skip(t, it.Cmd, it.Skip)
			case it.Fails != "":
				g.RunFails(t, it.Cmd, it.Fails)
			default:
				g.Run(t, it.Cmd)
			}
		})
	}
	t.Logf("%d distinct commands: %d run, %d documented failures, %d not run", s.Len(), run, failing, skipped)
}
