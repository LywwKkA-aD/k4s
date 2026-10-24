package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// mountedForFrames is the root at 120x40 on the fake cluster with its first
// view loaded.
func mountedForFrames(t testing.TB) Model {
	t.Helper()
	m, _ := tuitest.Mount(t, New(tuitest.NewFakeClient(t), nil, instantFrames()), 120, 40)
	return m
}

// composed is the frame m composes from scratch, with no memo to reuse.
func composed(m Model) string {
	m.frames = nil
	return m.View().Content
}

func TestViewReusesTheFrameWhenNothingChanged(t *testing.T) {
	t.Parallel()

	m := mountedForFrames(t)
	first := m.View().Content
	if want := composed(m); first != want {
		t.Fatalf("first frame differs from a fresh compose:\n%s\nwant:\n%s", tuitest.Strip(first), tuitest.Strip(want))
	}

	// A marker kept for the same key comes back only if View hands back
	// the memo instead of composing again.
	m.frames.put(m.frames.key, "reused")
	if got := m.View().Content; got != "reused" {
		t.Fatalf("an unchanged screen was composed again:\n%s", tuitest.Strip(got))
	}
}

func TestViewComposesAgainWhenAnInputChanged(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msgs []tea.Msg
	}{
		{name: "header namespace", msgs: []tea.Msg{views.NamespaceSelectedMsg{Namespace: tuitest.NamespaceDemo}}},
		{name: "footer status", msgs: []tea.Msg{views.StatusMsg{Level: status.Warn, Text: "something to say"}}},
		{name: "body focus", msgs: []tea.Msg{tuitest.Press("tab")}},
		{name: "terminal size", msgs: []tea.Msg{tea.WindowSizeMsg{Width: 100, Height: 30}}},
		{name: "help popup", msgs: []tea.Msg{tuitest.Press("?")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := mountedForFrames(t)
			before := m.View().Content
			m, _ = tuitest.Drive(t, m, tt.msgs...)
			got := m.View().Content
			if got == before {
				t.Fatalf("the frame did not change:\n%s", tuitest.Strip(got))
			}
			if want := composed(m); got != want {
				t.Fatalf("a stale frame was reused:\n%s\nwant:\n%s", tuitest.Strip(got), tuitest.Strip(want))
			}
		})
	}
}

func TestFrameMemoMissesOnAnyChange(t *testing.T) {
	t.Parallel()

	base := frameKey{header: "h", body: "b", footer: "f", width: 10, height: 5}
	c := &frameMemo{}
	if _, ok := c.get(base); ok {
		t.Fatal("an empty memo hit")
	}
	c.put(base, "frame")
	if got, ok := c.get(base); !ok || got != "frame" {
		t.Fatalf("get(base) = %q, %v; want the frame put for it", got, ok)
	}

	tests := []struct {
		name string
		edit func(frameKey) frameKey
	}{
		{name: "header", edit: func(k frameKey) frameKey { k.header = "h2"; return k }},
		{name: "body", edit: func(k frameKey) frameKey { k.body = "b2"; return k }},
		{name: "footer", edit: func(k frameKey) frameKey { k.footer = "f2"; return k }},
		{name: "width", edit: func(k frameKey) frameKey { k.width++; return k }},
		{name: "height", edit: func(k frameKey) frameKey { k.height++; return k }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, ok := c.get(tt.edit(base)); ok {
				t.Errorf("a key with another %s hit with %q", tt.name, got)
			}
		})
	}
}

func TestNilFrameMemoNeverHits(t *testing.T) {
	t.Parallel()

	var c *frameMemo
	k := frameKey{header: "h"}
	c.put(k, "frame")
	if got, ok := c.get(k); ok {
		t.Fatalf("a nil memo hit with %q", got)
	}
}

// BenchmarkViewUnchanged is the cost of a View that changes nothing, the
// common case: Bubble Tea asks after every message.
func BenchmarkViewUnchanged(b *testing.B) {
	m := mountedForFrames(b)
	b.ReportAllocs()
	for b.Loop() {
		_ = m.View()
	}
}
