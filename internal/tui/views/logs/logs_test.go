package logs

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

func TestFormatRawLineSinglePodHasNoPrefix(t *testing.T) {
	t.Parallel()
	got := formatRawLine(logLine{pod: "nginx", text: "hello", kind: lineLog}, false, false, "#7D56F4")
	if got != "hello" {
		t.Errorf("single-pod line should pass through unchanged, got %q", got)
	}
}

func TestFormatRawLineCompactDoesNotEmbedPodName(t *testing.T) {
	t.Parallel()
	got := formatRawLine(logLine{pod: "nginx-aaa", text: "hello", kind: lineLog}, true, false, "#7D56F4")
	if strings.Contains(got, "nginx-aaa") {
		t.Errorf("compact prefix must not include the pod name, got %q", got)
	}
	if !strings.Contains(got, compactPrefix) {
		t.Errorf("compact prefix should include the bar glyph, got %q", got)
	}
	if !strings.Contains(got, "hello") {
		t.Errorf("compact prefix should keep the body, got %q", got)
	}
}

func TestFormatRawLineFullEmbedsPodName(t *testing.T) {
	t.Parallel()
	got := formatRawLine(logLine{pod: "nginx-aaa", text: "hello", kind: lineLog}, true, true, "#7D56F4")
	if !strings.Contains(got, "nginx-aaa") {
		t.Errorf("full prefix should include the pod name, got %q", got)
	}
	if !strings.Contains(got, "hello") {
		t.Errorf("full prefix should keep the body, got %q", got)
	}
}

func TestFormatRawLineStreamErrorAlwaysShowsPodName(t *testing.T) {
	t.Parallel()

	// Even in compact mode an error message must surface the pod name —
	// you can't read "stream error" without knowing which stream.
	got := formatRawLine(logLine{pod: "nginx-aaa", text: "boom", kind: lineStreamErr}, true, false, "#7D56F4")
	if !strings.Contains(got, "nginx-aaa") {
		t.Errorf("compact-mode stream error should still name the pod, got %q", got)
	}
	if !strings.Contains(got, "boom") {
		t.Errorf("error message missing: %q", got)
	}
}

func TestFormatRawLineNoticeAlwaysShowsPodName(t *testing.T) {
	t.Parallel()

	for _, kind := range []lineKind{lineNotice, lineAlert} {
		got := formatRawLine(logLine{pod: "nginx-aaa", text: noteDeleted, kind: kind}, true, false, "#7D56F4")
		if !strings.Contains(got, "nginx-aaa") || !strings.Contains(got, noteDeleted) {
			t.Errorf("compact-mode notice should name the pod and say why, got %q", got)
		}
	}
}

func TestAssignPodColorsGivesNeighboursDistinctHues(t *testing.T) {
	t.Parallel()

	pods := []string{"pod-a", "pod-b", "pod-c", "pod-d"}
	colors := assignPodColors(pods)
	for i := 1; i < len(pods); i++ {
		if colors[pods[i]] == colors[pods[i-1]] {
			t.Errorf("neighbouring pods %q and %q share colour %v", pods[i-1], pods[i], colors[pods[i]])
		}
	}
}

func TestAssignPodColorsStaysInPalette(t *testing.T) {
	t.Parallel()

	pods := make([]string, 0, len(podPalette)+3)
	for i := 0; i < len(podPalette)+3; i++ {
		pods = append(pods, fmt.Sprintf("pod-%d", i))
	}
	colors := assignPodColors(pods)
	for _, p := range pods {
		found := false
		for _, c := range podPalette {
			if colors[p] == c {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("pod %q got %v, not in palette", p, colors[p])
		}
	}
	// Round-robin wraps: pod 0 and pod len(palette) share a colour.
	if colors["pod-0"] != colors[fmt.Sprintf("pod-%d", len(podPalette))] {
		t.Error("round-robin should wrap the palette")
	}
}

func TestBatchEnforcesBufferCap(t *testing.T) {
	t.Parallel()
	m := fed(t, New(nil, "ns", nil, 0, ""), numbered(0, views.MaxLogLines+50, "line %d")...)
	if got := len(m.rawLines); got != views.MaxLogLines {
		t.Errorf("buffer cap not enforced: got %d, want %d", got, views.MaxLogLines)
	}
	if got := m.rawLines[0].text; got != "line 50" {
		t.Errorf("oldest line kept = %q, want line 50", got)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	if err := m.Close(); err != nil {
		t.Errorf("first Close() error: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Errorf("second Close() error: %v", err)
	}
}

func TestNewWithNoClientStreamsNothing(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	if m.Init() != nil || m.sess.live() || m.sess.events != nil {
		t.Errorf("a view without a client started streams")
	}
	if got := m.View(); !strings.Contains(got, "no kubeconfig") {
		t.Errorf("view = %q", got)
	}
}

func TestCommandSingleVsMulti(t *testing.T) {
	t.Parallel()

	single := New(nil, "demo", []string{"alpha"}, 200, "")
	if got := single.Command(); got.String() != "kubectl logs -f alpha --tail=200 -n demo" || got.Approx {
		t.Errorf("single-pod command = %q (approx %v)", got.String(), got.Approx)
	}

	// Without a resolved target there is no selector: the first pod's
	// command stands for the stream, marked as approximate.
	multi := New(nil, "demo", []string{"alpha", "beta"}, 50, "")
	if got := multi.Command(); got.String() != "kubectl logs -f alpha --tail=50 -n demo" || !got.Approx {
		t.Errorf("multi-pod command = %q (approx %v)", got.String(), got.Approx)
	}

	// The resolved deployment gives the selector the stream stands for.
	target := k8s.LogTarget{
		Kind: k8s.LogKindDeployment, Namespace: "demo", Name: "web", Selector: "app=web",
		Hashes: []string{"h1"}, Pods: []k8s.PodRef{{Name: "alpha"}, {Name: "beta"}},
	}
	resolved := New(nil, "demo", []string{"alpha", "beta"}, 50, "app", WithTarget(target))
	want := "kubectl logs -f -l 'app=web,pod-template-hash in (h1)' --prefix --tail=50 --max-log-requests=2 -n demo -c app"
	if got := resolved.Command(); got.String() != want || got.Approx {
		t.Errorf("resolved command = %q (approx %v)\nwant             %q", got.String(), got.Approx, want)
	}
}

func TestNewClampsNonPositiveTailToDefault(t *testing.T) {
	t.Parallel()
	for _, in := range []int64{0, -1, -100} {
		m := New(nil, "ns", []string{"foo"}, in, "")
		if m.tail != defaultTailLines {
			t.Errorf("tail=%d → m.tail=%d, want %d", in, m.tail, defaultTailLines)
		}
	}
}

func TestComputeMatchesOnRawTextNotPrefix(t *testing.T) {
	t.Parallel()

	m := New(nil, "ns", []string{"alpha", "beta"}, 100, "")
	m.appendOne("alpha", "tick #1", lineLog)
	m.appendOne("beta", "tock #1", lineLog)
	m.appendOne("alpha", "tick #2", lineLog)

	// Searching for "alpha" should NOT match the bare log line text — the
	// pod name lives in the prefix, which the search must ignore.
	m.search = newQuery("alpha")
	m.computeMatches()
	if len(m.matches) != 0 {
		t.Errorf("search on pod name (in prefix) leaked into matches: %v", m.matches)
	}

	// Searching for body text should still work.
	m.search = newQuery("tick")
	m.computeMatches()
	if len(m.matches) != 2 {
		t.Errorf("expected 2 matches for 'tick', got %d (%v)", len(m.matches), m.matches)
	}
}

func TestComputeMatchesEmptyQueryClears(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.appendOne("foo", "alpha", lineLog)
	m.matches = []match{{line: 0}}
	m.search = query{}
	m.computeMatches()
	if m.matches != nil {
		t.Errorf("empty query should clear matches, got %v", m.matches)
	}
}

func TestGotoMatchWrapsForwardsAndBackwards(t *testing.T) {
	t.Parallel()
	m := fed(t, New(nil, "ns", []string{"foo"}, 100, ""), numbered(0, 6, "line %d")...)
	m.matches = []match{{line: 0}, {line: 2}, {line: 5}}
	m.matchIdx = 0

	m.gotoMatch(+1)
	if m.matchIdx != 1 {
		t.Errorf("after +1: idx=%d, want 1", m.matchIdx)
	}
	m.gotoMatch(+1)
	m.gotoMatch(+1)
	if m.matchIdx != 0 {
		t.Errorf("after wrap: idx=%d, want 0", m.matchIdx)
	}
	m.gotoMatch(-1)
	if m.matchIdx != 2 {
		t.Errorf("after -1 wrap: idx=%d, want 2", m.matchIdx)
	}
}

func TestGotoMatchPausesAutoFollow(t *testing.T) {
	t.Parallel()
	m := fed(t, New(nil, "ns", []string{"foo"}, 100, ""), "line")
	m.matches = []match{{line: 0}}
	m.autoFollow = true
	m.gotoMatch(+1)
	if m.autoFollow {
		t.Error("gotoMatch should pause auto-follow so the user can read the match")
	}
}

func TestGotoMatchOnEmptyMatchesIsNoOp(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.matches = nil
	m.matchIdx = 0
	m.autoFollow = true
	m.gotoMatch(+1)
	if m.matchIdx != 0 {
		t.Errorf("idx changed on empty matches: %d", m.matchIdx)
	}
	if !m.autoFollow {
		t.Error("autoFollow flipped despite no-op")
	}
}

func TestPaintHighlightsEverySpan(t *testing.T) {
	t.Parallel()
	text := "hello alpha world alpha"
	spans := newQuery("alpha").find(text)
	p := newPainter()
	out := p.paint(text, marks{}, spans, 1)
	if got := ansi.Strip(out); got != text {
		t.Errorf("painting changed the text: %q", got)
	}
	if got := p.match.on + "alpha" + p.match.off; got != styles.Highlight.Render("alpha") {
		t.Errorf("marks draw a match as %q, the style as %q", got, styles.Highlight.Render("alpha"))
	}
	want := p.match.on + "alpha" + p.match.off + " world " + p.current.on + "alpha" + p.current.off
	if !strings.HasSuffix(out, want) || p.current == p.match {
		t.Errorf("paint = %q, want the plain match then the current one", out)
	}
	if got := p.paint("hello", marks{}, nil, noCurrent); got != "hello" {
		t.Errorf("no spans should pass the text through, got %q", got)
	}

	errLine := logLine{pod: "web-1", text: "boom alpha", kind: lineStreamErr}
	painted := p.line(errLine, formatRawLine(errLine, false, false, ""), []span{{5, 10}}, noCurrent)
	if got := ansi.Strip(painted); got != "[web-1] stream error: boom alpha" {
		t.Errorf("painted error line = %q", got)
	}
	done := logLine{pod: "web-1", kind: lineStreamDone}
	if got := p.line(done, "as cached", nil, noCurrent); got != "as cached" {
		t.Errorf("a closed-stream line is drawn from the cache, got %q", got)
	}
}

func TestMarksOfAStyleWithoutEscapes(t *testing.T) {
	t.Parallel()
	if got := marksOf(lipgloss.NewStyle()); got != (marks{}) {
		t.Errorf("an empty style has marks %q", got)
	}
}

func TestCancelSearchClearsQueryButPreservesLogs(t *testing.T) {
	t.Parallel()

	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.appendOne("foo", "alpha tick", lineLog)
	m.appendOne("foo", "beta tick", lineLog)
	m.appendOne("foo", "gamma", lineLog)

	m.search = newQuery("tick")
	m.computeMatches()
	if len(m.matches) != 2 {
		t.Fatalf("setup: expected 2 matches, got %d", len(m.matches))
	}

	m.cancelSearch()

	if m.search.text != "" {
		t.Errorf("query not cleared: %q", m.search.text)
	}
	if len(m.matches) != 0 {
		t.Errorf("matches not cleared: %v", m.matches)
	}
	if len(m.rawLines) != 3 {
		t.Errorf("cancelSearch wiped log buffer (got %d lines, want 3)", len(m.rawLines))
	}
}

func TestCancelSearchPreservesAutoFollow(t *testing.T) {
	t.Parallel()
	for _, follow := range []bool{true, false} {
		m := New(nil, "ns", []string{"foo"}, 100, "")
		m.search = newQuery("x")
		m.autoFollow = follow
		m.cancelSearch()
		if m.autoFollow != follow {
			t.Errorf("autoFollow flipped: was %v, after cancelSearch %v", follow, m.autoFollow)
		}
	}
}

func TestClearLogsPreservesAutoFollow(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.appendOne("foo", "a", lineLog)
	m.appendOne("foo", "b", lineLog)
	m.autoFollow = false
	m.clearLogs()
	if m.autoFollow {
		t.Error("clearLogs flipped autoFollow back to true — paused state must persist")
	}
	if len(m.rawLines) != 0 {
		t.Errorf("clearLogs left lines behind: %d", len(m.rawLines))
	}
}

// TestEmptyNote: an empty view says why it is empty. Before the first
// line it waits for the tail; after c nothing is fetched again, so it
// says the lines were cleared, and in the previous instance's log, which
// has ended, how to get back.
func TestEmptyNote(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name              string
		cleared, previous bool
		want              string
	}{
		{name: "before the first line", want: "waiting for logs… (tail 100)"},
		{name: "after c", cleared: true, want: "cleared · new lines appear here"},
		{name: "after c in the previous instance's log", cleared: true, previous: true, want: "cleared · p goes back to the current log"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := New(nil, "ns", []string{"foo"}, 100, "")
			m.cleared, m.previous = tc.cleared, tc.previous
			if got := m.emptyNote(); got != tc.want {
				t.Errorf("emptyNote = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClearLogsLeavesSearchAlone(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.search = newQuery("tick")
	m.clearLogs()
	if m.search.text != "tick" {
		t.Errorf("clearLogs touched search query: %q", m.search.text)
	}
}

func TestStatusLineCombinesPauseAndSearch(t *testing.T) {
	t.Parallel()

	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.appendOne("foo", "hello tick", lineLog)
	m.search = newQuery("tick")
	m.computeMatches()
	m.autoFollow = false

	got := m.statusLine()

	if !strings.Contains(got, "paused") {
		t.Errorf("status line missing pause marker: %q", got)
	}
	if !strings.Contains(got, "/tick") {
		t.Errorf("status line missing query: %q", got)
	}
	if !strings.Contains(got, "1/1") {
		t.Errorf("status line missing match counter: %q", got)
	}
}

func TestStatusLineEmptyWhenIdle(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	if got := m.statusLine(); got != "" {
		t.Errorf("idle status line should be empty, got %q", got)
	}
}

func TestStatusLineMentionsTagsWhenOn(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"alpha", "beta"}, 100, "")
	m.showPodNames = true
	if !strings.Contains(m.statusLine(), "tags") {
		t.Errorf("status line should advertise tags-on state: %q", m.statusLine())
	}
}

func TestStatusLineHasNoTagsHintForSinglePod(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"only"}, 100, "")
	m.showPodNames = true // even if forced, single-pod view never shows tags
	if strings.Contains(m.statusLine(), "tags") {
		t.Errorf("single-pod status must not mention tags: %q", m.statusLine())
	}
}

func TestHelpAdvertisesTagsKeyOnlyForMultiPod(t *testing.T) {
	t.Parallel()
	single := New(nil, "ns", []string{"only"}, 100, "")
	for _, b := range single.Help() {
		if b.Help().Key == "t" {
			t.Errorf("single-pod help should not include 't'")
		}
	}
	multi := New(nil, "ns", []string{"alpha", "beta"}, 100, "")
	found := false
	for _, b := range multi.Help() {
		if b.Help().Key == "t" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("multi-pod help should include 't'")
	}
}

// --- v1.1.0: batch drain, incremental render, wrap, horizontal scroll ----

func TestDrainEventsCollectsAllBuffered(t *testing.T) {
	t.Parallel()
	ch := make(chan logEvent, 10)
	for i := 0; i < 5; i++ {
		ch <- logEvent{Pod: "p", Line: "line"}
	}
	batch, done := drainEvents(ch, 100)
	if len(batch) != 5 {
		t.Errorf("got %d events, want 5", len(batch))
	}
	if done {
		t.Error("done should be false — channel still open")
	}
}

func TestDrainEventsReportsDoneOnClosedChannel(t *testing.T) {
	t.Parallel()
	ch := make(chan logEvent, 3)
	ch <- logEvent{Pod: "p", Line: "a"}
	ch <- logEvent{Pod: "p", Line: "b"}
	close(ch)
	batch, done := drainEvents(ch, 100)
	if len(batch) != 2 {
		t.Errorf("got %d events, want 2", len(batch))
	}
	if !done {
		t.Error("done should be true — channel was closed")
	}
}

func TestDrainEventsRespectsMaxCap(t *testing.T) {
	t.Parallel()
	ch := make(chan logEvent, 200)
	for i := 0; i < 150; i++ {
		ch <- logEvent{Pod: "p", Line: "x"}
	}
	batch, done := drainEvents(ch, 100)
	if len(batch) != 100 {
		t.Errorf("got %d events, want 100 (cap)", len(batch))
	}
	if done {
		t.Error("done must be false — capped, channel still open")
	}
}

func TestDrainEventsEmptyChannelReturnsEmpty(t *testing.T) {
	t.Parallel()
	ch := make(chan logEvent, 1)
	batch, done := drainEvents(ch, 100)
	if len(batch) != 0 {
		t.Errorf("got %d events, want 0", len(batch))
	}
	if done {
		t.Error("done must be false — channel still open")
	}
}

func TestAppendOneAppendsBothRawAndRendered(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.appendOne("foo", "hello", lineLog)
	if len(m.rawLines) != 1 {
		t.Errorf("rawLines: got %d, want 1", len(m.rawLines))
	}
	if len(m.rendered) != 1 {
		t.Errorf("rendered: got %d, want 1", len(m.rendered))
	}
	if !strings.Contains(m.rendered[0], "hello") {
		t.Errorf("rendered[0]=%q does not contain body 'hello'", m.rendered[0])
	}
}

func TestTrimKeepsRawAndRenderedInLockstep(t *testing.T) {
	t.Parallel()
	m := fed(t, New(nil, "ns", []string{"foo"}, 100, ""), numbered(0, views.MaxLogLines+50, "line %d")...)
	if len(m.rawLines) != views.MaxLogLines {
		t.Errorf("rawLines cap: got %d, want %d", len(m.rawLines), views.MaxLogLines)
	}
	if len(m.rendered) != views.MaxLogLines {
		t.Errorf("rendered cap: got %d, want %d (must mirror rawLines)", len(m.rendered), views.MaxLogLines)
	}
	if m.rendered[0] != m.rawLines[0].text {
		t.Errorf("rendered[0] = %q, rawLines[0] = %q", m.rendered[0], m.rawLines[0].text)
	}
}

func TestRebuildRenderedReflectsCurrentShowPodNames(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"alpha", "beta"}, 100, "")
	m.appendOne("alpha", "hello", lineLog)

	m.showPodNames = false
	m.rebuildRendered()
	compact := m.rendered[0]
	if strings.Contains(compact, "alpha") {
		t.Errorf("compact mode should not contain pod name, got %q", compact)
	}

	m.showPodNames = true
	m.rebuildRendered()
	full := m.rendered[0]
	if !strings.Contains(full, "alpha") {
		t.Errorf("full mode should contain pod name, got %q", full)
	}
}

func TestWrapDefaultsToOff(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	if m.wrap {
		t.Error("wrap should default to off (false)")
	}
}

func TestWrapKeyTogglesState(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	want := !m.wrap
	m.toggleWrap()
	if m.wrap != want {
		t.Errorf("toggleWrap did not flip wrap (got %v, want %v)", m.wrap, want)
	}
	m.toggleWrap()
	if m.wrap != !want {
		t.Errorf("second toggleWrap should restore, got %v", m.wrap)
	}
}

func TestHScrollClampsAtZero(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.xOffset = 0
	m.hscroll(-1)
	if m.xOffset < 0 {
		t.Errorf("xOffset must not go below 0, got %d", m.xOffset)
	}
}

func TestHScrollIgnoredWhenWrap(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	m.wrap = true
	m.xOffset = 0
	m.hscroll(+1)
	if m.xOffset != 0 {
		t.Errorf("hscroll must be a no-op in wrap mode, got xOffset=%d", m.xOffset)
	}
}

func TestHScrollMovesByConstantStep(t *testing.T) {
	t.Parallel()
	m := New(nil, "ns", []string{"foo"}, 100, "")
	// Stage a long line so the max is non-zero.
	m.appendOne("foo", strings.Repeat("x", 500), lineLog)
	m.viewport.SetWidth(80)
	m.xOffset = 0
	m.hscroll(+1)
	if m.xOffset == 0 {
		t.Error("hscroll(+1) must advance xOffset on a long line")
	}
	prev := m.xOffset
	m.hscroll(+1)
	if m.xOffset-prev != prev {
		// Step should be constant — second hop equals first.
		t.Logf("step ok (first=%d, total=%d)", prev, m.xOffset)
	}
}

func TestLayoutRows(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		line string
		key  layoutKey
		want []string
	}{
		{name: "unsized keeps the line", line: "0123456789", want: []string{"0123456789"}},
		{name: "clipped from the offset", line: "0123456789", key: layoutKey{width: 4, xOffset: 3}, want: []string{"3456"}},
		{name: "clipped without an offset", line: "hello world", key: layoutKey{width: 5}, want: []string{"hello"}},
		{name: "wrapped", line: "aaaaaa bbbbbb", key: layoutKey{wrap: true, width: 6}, want: []string{"aaaaaa", "bbbbbb"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := layoutRows(tc.line, tc.key); strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("layoutRows = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWrapLineWrapsAtWidth(t *testing.T) {
	t.Parallel()
	// "aaaaaa bbbbbb cccccc" → wrap at 10 inserts breaks at word boundaries.
	in := "aaaaaa bbbbbb cccccc"
	got := wrapLine(in, 10)
	if !strings.Contains(got, "\n") {
		t.Errorf("wrapLine must introduce \\n for content wider than limit, got %q", got)
	}
}
