package overlay_test

import (
	"strings"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/tui/overlay"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

func TestRestoreConfirmKeys(t *testing.T) {
	t.Parallel()

	revive := overlay.RestoreDecisionMsg{Revive: true}
	skip := overlay.RestoreDecisionMsg{}
	cases := []struct {
		key  string
		want *overlay.RestoreDecisionMsg // nil: the key is ignored
	}{
		{key: "y"},
		{key: "Y"},
		{key: "enter", want: &revive},
		{key: "n", want: &skip},
		{key: "N", want: &skip},
		{key: "q", want: &skip},
		{key: "esc", want: &skip},
		{key: "x"},
		{key: ":"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Parallel()
			clk := newClock()
			o := overlay.NewRestore(saved(2), clk.Now)
			clk.Advance(overlay.Grace)
			o, out := feed(t, o, tuitest.Press(tc.key))
			if tc.want == nil {
				requireOpen(t, o)
				return
			}
			if o != nil || len(out) != 1 || !tuitest.Contains(out, *tc.want) {
				t.Fatalf("open=%v, messages %s, want %+v", o != nil, tuitest.Describe(out), *tc.want)
			}
		})
	}
}

// TestConfirmGracePeriod: keys typed ahead, before the user can have read
// the question, must not answer it.
func TestConfirmGracePeriod(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		after  time.Duration
		answer bool
	}{
		{name: "at once", after: 0},
		{name: "just inside", after: overlay.Grace - time.Millisecond},
		{name: "at the grace", after: overlay.Grace, answer: true},
		{name: "later", after: time.Minute, answer: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clk := newClock()
			o := overlay.NewRestore(saved(1), clk.Now)
			clk.Advance(tc.after)
			next, cmd := o.Update(tuitest.Enter())
			if !tc.answer {
				if next == nil || cmd != nil {
					t.Fatalf("a key %v after opening answered", tc.after)
				}
				return
			}
			if next != nil || cmd == nil {
				t.Fatalf("a key %v after opening was dropped", tc.after)
			}
		})
	}
}

// TestRestoreConfirmView: the question names the forwards it would
// revive, the first few, and counts the rest.
func TestRestoreConfirmView(t *testing.T) {
	t.Parallel()

	now := newClock().Now
	cases := []struct {
		count  int
		want   []string
		refute string
	}{
		{count: 1, want: []string{"Found 1 saved forward from a previous session:\n  pod/web-0 · demo · 19000 → 80\n"}},
		{count: 3, want: []string{"Found 3 saved forwards from a previous session:", "pod/web-0", "pod/web-1", "  pod/web-2 · demo · 19002 → 80\n"}, refute: "more"},
		{count: 5, want: []string{"Found 5 saved forwards from a previous session:", "pod/web-2 · demo · 19002 → 80\n  +2 more\n"}, refute: "pod/web-3"},
	}
	for _, tc := range cases {
		o := overlay.NewRestore(saved(tc.count), now)
		requireShows(t, o, append(tc.want, "restore port-forwards", "Enter revive all · n / Esc skip")...)
		if tc.refute != "" && strings.Contains(screen(o), tc.refute) {
			t.Errorf("%d saved: question shows %q:\n%s", tc.count, tc.refute, screen(o))
		}
	}
	o := overlay.NewRestore(saved(5), now)
	for width := 1; width <= 80; width++ {
		requireNarrow(t, o, width)
	}
}

func TestRestoreListsTheClusters(t *testing.T) {
	t.Parallel()

	o := overlay.NewRestore(saved(3), newClock().Now, "default · 127.0.0.1:6443", "default · unknown cluster, confirm")
	requireShows(t, o,
		"Found 3 saved forwards from a previous session:",
		"\nsaved for:\n  default · 127.0.0.1:6443\n",
		"\n  default · unknown cluster, confirm\n",
		"Enter revive all · n / Esc skip",
	)
	for width := 1; width <= 80; width++ {
		requireNarrow(t, o, width)
	}
}

func TestConfirmIgnoresOtherMessages(t *testing.T) {
	t.Parallel()

	clk := newClock()
	o := overlay.NewRestore(saved(1), clk.Now)
	clk.Advance(time.Hour)
	o, _ = feed(t, o, tuitest.Paste("y"), tuitest.Resize(80, 24))
	requireShows(t, o, "restore port-forwards")
}

func TestConfirmWithoutAnAnswerMessage(t *testing.T) {
	t.Parallel()

	clk := newClock()
	o := overlay.NewConfirm(overlay.Confirm{Title: "really?", Question: "Drop it?", Yes: overlay.RestoreDecisionMsg{Revive: true}}, clk.Now)
	requireShows(t, o, "really?", "Drop it?")
	clk.Advance(overlay.Grace)
	next, cmd := o.Update(tuitest.Press("n"))
	if next != nil || cmd != nil {
		t.Fatalf("no closed with open=%v cmd=%v", next != nil, cmd != nil)
	}
}
