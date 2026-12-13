package tuitest_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/async"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestInjectedDriverWaitsForSlowWork: a Cmd that answers well after the
// default deadline, as a refresh can on a loaded machine, is delivered.
func TestInjectedDriverWaitsForSlowWork(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	time.AfterFunc(2*tuitest.DefaultCmdTimeout, func() { close(release) })
	slow := func() tea.Msg {
		<-release
		return label("slow")
	}
	p := probe{react: reactions(map[label]tea.Cmd{"go": slow})}
	m, out := tuitest.DriveWith(t, tuitest.Driver{Injected: true}, p, label("go"))
	if got := labels(out); !slices.Equal(got, []label{"slow"}) {
		t.Errorf("emitted %v, want the slow reply", got)
	}
	if got := m.seen; !slices.Equal(got, []label{"go", "slow"}) {
		t.Errorf("model saw %v, want the slow reply fed back", got)
	}
}

// TestInjectedDriverFailsAHungCmd: with every clock injected nothing waits
// on wall time, so a Cmd that reaches the guard fails the test.
func TestInjectedDriverFailsAHungCmd(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	defer close(release)
	hung := func() tea.Msg {
		<-release
		return label("late")
	}
	p := probe{react: reactions(map[label]tea.Cmd{"go": hung})}
	_, errs := record(func(tb testing.TB) {
		tuitest.DriveWith(tb, tuitest.Driver{Injected: true, Guard: 20 * time.Millisecond}, p, label("go"))
	}).failures()
	if !anyContains(errs, "still runs after 20ms") {
		t.Errorf("errors %q, want the hung Cmd named", errs)
	}
}

// logRecorder is the running test with its log lines sent to lines.
type logRecorder struct {
	testing.TB
	lines chan string
}

func (l *logRecorder) Logf(format string, args ...any) {
	l.lines <- fmt.Sprintf(format, args...)
}

// TestDefaultDriverNotesALateWorkReply: a request's reply that misses the
// default deadline is still dropped, and the test's log says which one.
func TestDefaultDriverNotesALateWorkReply(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	work := func() tea.Msg {
		<-release
		return async.Result[int]{Value: 1}
	}
	lr := &logRecorder{TB: t, lines: make(chan string, 1)}
	p := probe{react: reactions(map[label]tea.Cmd{"go": work})}
	_, out := tuitest.DriveWith(lr, tuitest.Driver{CmdTimeout: 20 * time.Millisecond}, p, label("go"))
	if len(out) != 0 {
		t.Fatalf("emitted %s, want the late reply dropped", tuitest.Describe(out))
	}
	close(release)
	select {
	case line := <-lr.lines:
		if !strings.Contains(line, "async.Result[int]") || !strings.Contains(line, "dropped") {
			t.Errorf("log line %q does not name the dropped reply", line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the late reply was not noted")
	}
}

// TestInjectedDriverSkipsAnIdleWait: a Cmd written in one of the Waits
// that has nothing to deliver is skipped at the default deadline, while
// slow work beside it is still waited for.
func TestInjectedDriverSkipsAnIdleWait(t *testing.T) {
	t.Parallel()

	events := make(chan label)
	defer close(events)
	release := make(chan struct{})
	time.AfterFunc(2*tuitest.DefaultCmdTimeout, func() { close(release) })
	slow := func() tea.Msg {
		<-release
		return label("slow")
	}
	p := probe{react: reactions(map[label]tea.Cmd{"go": tea.Batch(awaitEvent(events), slow)})}
	d := tuitest.Driver{Injected: true, Waits: []string{"tuitest/helpers_test.go"}}
	_, out := tuitest.DriveWith(t, d, p, label("go"))
	if got := labels(out); !slices.Equal(got, []label{"slow"}) {
		t.Errorf("emitted %v, want the slow reply alone", got)
	}
}
