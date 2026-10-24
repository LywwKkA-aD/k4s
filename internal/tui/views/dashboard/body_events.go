package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/viz"
)

const (
	// eventsInfo is panel 5's top border note: what kubectl events lists.
	eventsInfo = "type=Warning · 1h"
	// minMessageW is the narrowest MESSAGE column worth drawing, and
	// minObjectW the narrowest an OBJECT is cut to.
	minMessageW = 24
	minObjectW  = 24
	// objectCol is OBJECT's place in every step, and objectNSSep what
	// puts the namespace after the object.
	objectCol   = 2
	objectNSSep = " · "
)

// eventCols is one step of the column drop order: MESSAGE, then COUNT,
// then the namespace after the object.
type eventCols struct {
	message, count, ns bool
}

var eventSteps = []eventCols{
	{message: true, count: true, ns: true},
	{count: true, ns: true},
	{ns: true},
	{},
}

// eventsBody draws panel 5: the last hour as a strip, the newest
// warnings, and under them the changes k4s saw where there is room.
func eventsBody(f frame, w, h int) panelBody {
	n := ringShown(len(f.ring), f.kind, f.zoom, h)
	if n == 0 {
		return eventsList(f, w, h, 0)
	}
	body := eventsList(f, w, h-n-ringHead, n)
	body.lines = slices.Concat(body.lines, ringLines(f, f.ring[:n]))
	return body
}

// eventsList is panel 5 without the ring, in h lines; ringN rows follow
// it, which the cursor's place counts.
func eventsList(f frame, w, h, ringN int) panelBody {
	e := f.snap.Events
	body := panelBody{info: joinNotes(eventsInfo, nsNote(f.snap))}
	switch {
	case e.Avail.State == dash.StateForbidden:
		body.lines = []string{
			" " + f.paint(markUnknown) + " events forbidden",
			"   " + f.command(e.Avail.CanI),
		}
		return body
	case !readable(e.Avail):
		body.lines = []string{" " + f.unreadable("events", e.Avail)}
		return body
	case len(e.Rows) == 0:
		body.lines = []string{
			" " + f.paint(markOK) + " no warnings in the last hour",
			"   " + f.muted("events live about an hour"),
		}
		return body
	}
	items := eventItems(f.snap)
	var head []string
	if f.kind == kindWide {
		strip := []string{" " + eventsStrip(f, w-2)}
		head = fitHead(h, min(len(items), minListRows)+1, slices.Concat(strip, []string{""}), strip)
	}
	t := fitEvents(items, w-4, eventSteps, true)
	var table []string
	var hidden int
	if f.kind == kindMedium && !slices.Contains(t.head, "MESSAGE") {
		table, hidden = eventPairs(f, w, items, h-len(head))
	} else {
		table, hidden = eventTable(f, w, items, h-len(head), t)
	}
	body.lines = slices.Concat(head, table)
	listed := fmt.Sprintf("newest first · %d of %s", len(items), atLeast(e.Total, e.Truncated))
	body.footer = f.listFooter(dash.PanelEvents, len(items)+ringN, hidden, listed)
	return body
}

// eventsStrip is the ≈ count of warnings over the last hour, one cell per
// two minutes, and the totals.
func eventsStrip(f frame, w int) string {
	e := f.snap.Events
	vals := make([]float64, len(e.LastHour))
	for i, n := range e.LastHour {
		vals[i] = float64(n)
	}
	text := f.ds.Approx.Render(styles.GlyphApprox) + " last hour " + viz.Spark(f.th, len(vals), vals, 0) +
		"   " + warningsCount(e) + " · " + plural(e.Reasons, "reason", "reasons") + " · " + plural(e.Objects, "object", "objects")
	return cutText(text, w)
}

// eventTable is the header and the warnings that fit in room lines, the
// cursor's row kept on screen; hidden counts the rows left out.
func eventTable(f frame, w int, items []eventItem, room int, t eventLayout) (lines []string, hidden int) {
	avail := w - 4
	lines = []string{f.muted("   " + t.c.join(t.head))}
	sel := f.selectedIn(dash.PanelEvents, eventRows(items))
	room = max(room-1, 0)
	start := window(len(items), room, sel)
	for i := start; i < min(len(items), start+room); i++ {
		text := f.paint(eventMark(items[i].e)) + " " + cutText(t.c.join(t.cells[i]), avail)
		lines = append(lines, f.listLine(text, i == sel))
	}
	return lines, len(items) - (len(lines) - 1)
}

// eventPairs is the medium layout's warnings, two lines each: when, why
// and what over the message. They need no header.
func eventPairs(f frame, w int, items []eventItem, room int) (lines []string, hidden int) {
	avail := w - 4
	t := fitEvents(items, avail, eventSteps[1:], false)
	sel := f.selectedIn(dash.PanelEvents, eventRows(items))
	fit := max(room/2, 0)
	start := window(len(items), fit, sel)
	for i := start; i < min(len(items), start+fit); i++ {
		top := f.paint(eventMark(items[i].e)) + " " + cutText(t.c.join(t.cells[i]), avail)
		msg := "    " + cutText(clean(items[i].e.Message), w-6)
		if i == sel {
			lines = append(lines, f.listLine(top, true), f.ds.Selection.Render(" "+msg))
			continue
		}
		lines = append(lines, " "+top, " "+f.muted(msg))
	}
	return lines, len(items) - len(lines)/2
}

func eventRows(items []eventItem) []row {
	out := make([]row, 0, len(items))
	for _, it := range items {
		out = append(out, it.row)
	}
	return out
}

// eventLayout is a measured events table: its columns, header and cells.
type eventLayout struct {
	c     cols
	head  []string
	cells [][]string
}

// fitEvents picks the widest of steps that fits in avail, the last one
// when none does. The message is the last column and is cut at the edge,
// so it fits when it keeps minMessageW columns; a long object is cut to
// its share first (see shareObject). Without a header drawn, the header
// sets no width.
func fitEvents(items []eventItem, avail int, steps []eventCols, headed bool) eventLayout {
	var t eventLayout
	for _, step := range steps {
		t.head, t.cells = eventCells(items, step)
		sized := t.head
		if !headed {
			sized = make([]string, len(t.head))
		}
		t.c = measure(sized, t.cells, nil, nil)
		need := t.c.width()
		if step.message {
			t = shareObject(t, avail)
			need = t.c.width() + minMessageW - t.c.widths[len(t.c.widths)-1]
		}
		if need <= avail {
			break
		}
	}
	return t
}

// cutObject cuts "kind/name · namespace" to w columns in the name, so the
// namespace stays: it drops only with its column step.
func cutObject(cell string, w int) string {
	name, ns, ok := strings.Cut(cell, objectNSSep)
	if !ok {
		return cutText(cell, w)
	}
	return cutText(name, w-ansi.StringWidth(objectNSSep+ns)) + objectNSSep + ns
}

// objectFloor is the narrowest OBJECT cut: minObjectW, and room for each
// namespace after minObjectW/2 columns of its name.
func objectFloor(cells [][]string) int {
	floor := minObjectW
	for _, r := range cells {
		if _, ns, ok := strings.Cut(r[objectCol], objectNSSep); ok {
			floor = max(floor, minObjectW/2+ansi.StringWidth(objectNSSep+ns))
		}
	}
	return floor
}

// shareObject cuts OBJECT where it and MESSAGE do not both fit: the object
// keeps what the message does not need, at least half of the room they
// share and at least its floor, so one long name does not pad the column
// while every message is cut short.
func shareObject(t eventLayout, avail int) eventLayout {
	msg := len(t.c.widths) - 1
	objW, msgW := t.c.widths[objectCol], t.c.widths[msg]
	room := avail - (t.c.width() - objW - msgW)
	if objW+msgW <= room {
		return t
	}
	w := max(room/2, room-msgW, objectFloor(t.cells))
	if objW <= w {
		return t
	}
	cells := make([][]string, 0, len(t.cells))
	for _, r := range t.cells {
		cut := slices.Clone(r)
		cut[objectCol] = cutObject(cut[objectCol], w)
		cells = append(cells, cut)
	}
	t.cells = cells
	t.c.widths = slices.Clone(t.c.widths)
	t.c.widths[objectCol] = w
	return t
}

func eventCells(items []eventItem, c eventCols) ([]string, [][]string) {
	head := []string{"LAST SEEN", "REASON", "OBJECT"}
	if c.count {
		head = append(head, "COUNT")
	}
	if c.message {
		head = append(head, "MESSAGE")
	}
	out := make([][]string, 0, len(items))
	for _, it := range items {
		e := it.e
		object := clean(e.Object.Kind + "/" + e.Object.Name)
		if c.ns && e.Object.Namespace != "" {
			object += objectNSSep + clean(e.Object.Namespace)
		}
		cells := []string{ago(e.Ago), clean(e.Reason), object}
		if c.count {
			cells = append(cells, fmt.Sprintf("×%d", e.Count))
		}
		if c.message {
			cells = append(cells, clean(e.Message))
		}
		out = append(out, cells)
	}
	return head, out
}
