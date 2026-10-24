package events

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/columns"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// specs are the columns of `kubectl events`. MESSAGE keeps twice the
// room of OBJECT and NAMESPACE while they give way, OBJECT is cut in the
// middle so a pod keeps its suffix, and LAST SEEN ("3m16s (x208 over
// 2d3h)") and REASON give after them. On the narrowest screens LAST SEEN,
// REASON, TYPE and NAMESPACE leave, in that order.
func specs(showNamespace bool) []columns.Spec {
	out := make([]columns.Spec, 0, 6)
	if showNamespace {
		out = append(out, columns.Spec{Title: "NAMESPACE", Min: 9, Flex: 1, Drop: 1})
	}
	return append(out,
		columns.Spec{Title: "LAST SEEN", Min: 9, Drop: 4},
		columns.Spec{Title: "TYPE", Min: 7, Drop: 2},
		columns.Spec{Title: "REASON", Min: 9, Drop: 3},
		columns.Spec{Title: "OBJECT", Min: 14, Flex: 1, Cut: columns.CutMiddle},
		columns.Spec{Title: "MESSAGE", Min: 20, Flex: 2},
	)
}

// laidOut is the table with the shown rows laid out for the screen.
func (m Model) laidOut() table.Model {
	return columns.Apply(m.table, m.width, specs(m.namespace == ""), m.rows)
}

// toItems makes every cell of evs inert once: what an event says is
// whatever its writer chose.
func toItems(evs []k8s.Event, showNamespace bool) []item {
	out := make([]item, 0, len(evs))
	for _, e := range evs {
		cells := make(table.Row, 0, 6)
		if showNamespace {
			cells = append(cells, cell(e.Namespace))
		}
		cells = append(cells,
			cell(e.LastSeen),
			cell(e.Type),
			cell(e.Reason),
			cell(e.Object.Kind+"/"+e.Object.Name),
			cell(e.Message),
		)
		out = append(out, item{event: e, cells: cells})
	}
	return out
}

// blanks turns the whitespace a table cell cannot hold into spaces: a
// multi-line message keeps its words apart, and a tab, which the cell
// would widen after measuring it, cannot push the next column out.
var blanks = strings.NewReplacer("\n", " ", "\t", " ")

// cell is s on one inert line.
func cell(s string) string {
	return sanitize.Line(blanks.Replace(s))
}

// applyFilter rebuilds the rows from items through W and the filter, the
// newest maxRows of them. A non-empty keep is the row the cursor stays on
// when it is still listed.
func (m *Model) applyFilter(keep string) {
	m.typed, m.matched = 0, 0
	shown := make([]k8s.Event, 0, min(len(m.items), maxRows))
	rows := make([]table.Row, 0, cap(shown))
	for _, it := range m.items {
		if m.warnings && it.event.Type != typeWarning {
			continue
		}
		m.typed++
		if m.filter.Active() && !m.filter.Match(it.cells...) {
			continue
		}
		m.matched++
		if len(shown) < maxRows {
			shown = append(shown, it.event)
			rows = append(rows, it.cells)
		}
	}
	m.shown, m.rows = shown, rows
	m.table = m.laidOut()
	m.table = columns.WithHeight(m.table, max(m.tableHeight(), minTableRows))
	if i := m.rowIndex(keep); i >= 0 {
		m.moveCursor(i)
		return
	}
	// An empty table leaves the cursor at -1, and SetRows does not raise
	// it again when rows come back.
	if m.table.Cursor() < 0 && len(rows) > 0 {
		m.moveCursor(0)
	}
}

// rowIndex is the index of the row keyed key, -1 when it is not listed.
func (m Model) rowIndex(key string) int {
	if key == "" {
		return -1
	}
	for i, e := range m.shown {
		if views.RowKey(e.Namespace, e.Name) == key {
			return i
		}
	}
	return -1
}

// moveCursor puts the cursor on row i by moving it, not by SetCursor: the
// table scrolls only on a move, and a far row would stay off screen.
func (m *Model) moveCursor(i int) {
	cur := m.table.Cursor()
	switch {
	case cur < 0:
		m.table.SetCursor(0)
		m.table.MoveDown(i)
	case i > cur:
		m.table.MoveDown(i - cur)
	case i < cur:
		m.table.MoveUp(cur - i)
	}
}

// current is the event under the cursor.
func (m Model) current() (k8s.Event, bool) {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.shown) {
		return k8s.Event{}, false
	}
	return m.shown[i], true
}

// selectedKey is views.RowKey of the event under the cursor, "" for none.
func (m Model) selectedKey() string {
	e, ok := m.current()
	if !ok {
		return ""
	}
	return views.RowKey(e.Namespace, e.Name)
}

// note is the line above the table that says what the rows leave out:
// the namespace a forbidden -A fell back to, and the events past maxRows
// or past what was read.
func (m Model) note() string {
	parts := make([]string, 0, 3)
	if m.fellBack {
		parts = append(parts, "namespace "+m.namespace+": cluster-wide list forbidden")
	}
	if m.loaded && m.matched > len(m.shown) {
		parts = append(parts, fmt.Sprintf("showing newest %d of %d events", len(m.shown), m.matched))
	}
	if m.loaded && m.cut {
		// A list cut at the deadline holds fewer than k8s.MaxEvents.
		parts = append(parts, fmt.Sprintf("list cut at %d events", len(m.items)))
	}
	return strings.Join(parts, " · ")
}
