package tui_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// TestRecapGolden walks one session through view opens, describe, logs and
// exec, then prints the exit recap. Regenerate with
//
//	go test ./internal/tui -run TestRecapGolden -update
//
// It points PATH at an empty directory, so it does not run in parallel.
func TestRecapGolden(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	demo := tuitest.NamespaceDemo
	m := started(t, tuitest.NewFakeClient(t))
	m, _ = tuitest.Drive(t, m, colon("pods")...)
	m, _ = tuitest.Drive(t, m, views.DescribeRequestMsg{Kind: "pod", Namespace: demo, Name: tuitest.PodWeb1}, tuitest.Esc())
	m, _ = tuitest.Drive(t, m, views.LogsRequestMsg{Namespace: demo, Pods: []string{tuitest.PodWeb1}, Tail: 100}, tuitest.Esc())
	m, _ = tuitest.Drive(t, m, views.ExecRequestMsg{Namespace: demo, Pod: tuitest.PodWeb1, Container: tuitest.ContainerNginx})
	m, _ = tuitest.Drive(t, m, colon("deploy")...)
	m, _ = tuitest.Drive(t, m, colon("pods")...)

	var out bytes.Buffer
	if err := tui.WriteRecap(&out, m.Recap()); err != nil {
		t.Fatalf("WriteRecap: %v", err)
	}
	tuitest.Golden(t, "recap", out.String())
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestWriteRecap(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	if err := tui.WriteRecap(&out, nil); err != nil || out.Len() != 0 {
		t.Fatalf("an empty recap printed %q, err %v", out.String(), err)
	}
	if err := tui.WriteRecap(brokenWriter{}, []string{"kubectl get pods"}); err == nil {
		t.Fatal("a failed write went unreported")
	}
}

// A fresh session has shown no command yet: the landing dashboard is not a
// command the user asked for.
func TestRecapStartsEmpty(t *testing.T) {
	t.Parallel()

	if got := started(t, tuitest.NewFakeClient(t)).Recap(); len(got) != 0 {
		t.Fatalf("recap = %q, want none", got)
	}
}

// A key that changes the view's command in place (W in events, n in top)
// leads to a command of its own; moving around the dashboard does not.
func TestRecapNotesCommandsChangedInPlace(t *testing.T) {
	t.Parallel()

	m := started(t, tuitest.NewFakeClient(t))
	m, _ = tuitest.Drive(t, m, tuitest.Press("tab"), tuitest.Press("tab"), tuitest.Press("down"))
	if got := m.Recap(); len(got) != 0 {
		t.Fatalf("moving around the dashboard recorded %q", got)
	}
	m, _ = tuitest.Drive(t, m, then(colon("events"), tuitest.Keys("W"), colon("top"), tuitest.Keys("n"))...)
	want := []string{
		"kubectl events -A",
		"kubectl events -A --types=Warning",
		"kubectl top pods -A --sort-by=cpu",
		"≈ kubectl top nodes --sort-by=cpu",
	}
	if got := m.Recap(); !slices.Equal(got, want) {
		t.Fatalf("recap = %q, want %q", got, want)
	}
}

// Going back to the dashboard is not a command the user asked for, and its
// footer follows a cursor the user left there: nothing of it is recorded.
func TestRecapLeavesTheDashboardOut(t *testing.T) {
	t.Parallel()

	m := started(t, tuitest.NewFakeClient(t))
	m, _ = tuitest.Drive(t, m, then(tuitest.Keys("1"), []tea.Msg{tuitest.Press("down")}, colon("nodes"), tuitest.Keys("q"), colon("dashboard"))...)
	if got, want := m.Recap(), []string{"kubectl get nodes -o wide"}; !slices.Equal(got, want) {
		t.Fatalf("recap = %q, want %q", got, want)
	}
}
