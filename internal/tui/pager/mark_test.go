package pager_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/pager"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// TestResumeBringsTheReaderBack: a new pager resumed at an old one's Mark
// shows, once the same text arrives, what the old one showed: the line,
// the committed search and the match it was on, so n goes on from there.
func TestResumeBringsTheReaderBack(t *testing.T) {
	t.Parallel()

	search := []tea.Msg{tuitest.Press("/"), tuitest.Type("needle"), tuitest.Enter()}
	cases := []struct {
		name string
		keys []tea.Msg
	}{
		{name: "scrolled", keys: []tea.Msg{tuitest.Press("pgdown"), tuitest.Press("down")}},
		{name: "at the end", keys: []tea.Msg{tuitest.Press("G")}},
		{name: "on the third match", keys: append(search, tuitest.Press("n"), tuitest.Press("n"))},
		{name: "searched, then at the end", keys: append(search, tuitest.Press("G"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			left := feed(t, sized(text(50), 40, 10), tc.keys...)
			back := pager.New().SetSize(40, 10).Resume(left.Mark())
			back = back.Refresh(text(50))
			if got, want := strings.Join(screen(back), "\n"), strings.Join(screen(left), "\n"); got != want {
				t.Fatalf("resumed:\n%s\nwant as left:\n%s", got, want)
			}
			if back.Position() != left.Position() || back.Searching() != left.Searching() {
				t.Errorf("position %q searching %v, want %q %v", back.Position(), back.Searching(), left.Position(), left.Searching())
			}
			left, back = feed(t, left, tuitest.Press("n")), feed(t, back, tuitest.Press("n"))
			if got, want := strings.Join(screen(back), "\n"), strings.Join(screen(left), "\n"); got != want {
				t.Errorf("n after resuming:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// TestResumeWaitsForTheText: the size can come before the text; the line
// is taken from the text, and once only. A shorter text clamps it.
func TestResumeWaitsForTheText(t *testing.T) {
	t.Parallel()

	left := feed(t, sized(text(50), 40, 10), tuitest.Press("G"))
	back := pager.New().Resume(left.Mark()).SetSize(40, 10)
	back = back.Refresh(text(50))
	if got := back.Position(); got != "end" {
		t.Errorf("Position = %q, want end", got)
	}
	if got := feed(t, back, tuitest.Press("g")).Refresh(text(50)).Position(); got != "top · ↓ more" {
		t.Errorf("a second Refresh moved the reader again: Position = %q", got)
	}
	short := pager.New().SetSize(40, 10).Resume(left.Mark()).Refresh(text(12))
	if got := short.Position(); got != "end" {
		t.Errorf("shorter text: Position = %q, want end", got)
	}
}

func TestMarkOfAFreshPagerIsZero(t *testing.T) {
	t.Parallel()

	if got := sized(text(50), 40, 10).Mark(); got != (pager.Mark{}) {
		t.Errorf("Mark = %+v, want the zero Mark", got)
	}
}
