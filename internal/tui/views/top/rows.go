package top

import (
	"cmp"
	"slices"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/columns"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// newTable is an empty table in the list's styles; laidOut gives it the
// columns of the mode.
func newTable() table.Model {
	t := table.New(table.WithFocused(true), table.WithHeight(20))
	t.SetStyles(styles.Table())
	return t
}

// specs are the columns of `kubectl top pods` or `kubectl top nodes`. A
// pod name is cut in the middle, so the pods of one ReplicaSet keep the
// suffix that tells them apart.
func specs(md mode, showNamespace bool) []columns.Spec {
	usage := []columns.Spec{{Title: "CPU", Min: 5}, {Title: "MEMORY", Min: 6}}
	if md == modeNodes {
		return append([]columns.Spec{{Title: "NAME", Min: 16, Flex: 2}}, usage...)
	}
	out := make([]columns.Spec, 0, 4)
	if showNamespace {
		out = append(out, columns.Spec{Title: "NAMESPACE", Min: 9, Flex: 1, Drop: 1})
	}
	out = append(out, columns.Spec{Title: "NAME", Min: 16, Flex: 2, Cut: columns.CutMiddle})
	return append(out, usage...)
}

// laidOut is the table with the rows of the mode laid out for the screen.
func (m Model) laidOut() table.Model {
	return columns.Apply(m.table, m.width, specs(m.mode, m.namespace == ""), m.rows)
}

func (m Model) withSort(s sortKey) Model {
	m.sort = s
	return m
}

func otherSort(s sortKey) sortKey {
	if s == sortMemory {
		return sortCPU
	}
	return sortMemory
}

// usage is one row: its key, its sort values and its cells.
type usage struct {
	key      string
	cpu, mem int64
	cells    table.Row
	tieBreak string
}

// withRows rebuilds the table from the last answer, busiest first by the
// sort column; equal usage keeps a stable order by name.
func (m Model) withRows() Model {
	items := m.usages()
	slices.SortStableFunc(items, func(a, b usage) int {
		if c := cmp.Compare(m.sortValue(b), m.sortValue(a)); c != 0 {
			return c
		}
		return cmp.Compare(a.tieBreak, b.tieBreak)
	})
	rows := make([]table.Row, 0, len(items))
	keys := make([]string, 0, len(items))
	for _, u := range items {
		rows = append(rows, u.cells)
		keys = append(keys, u.key)
	}
	at, had := m.cursorKey()
	prev := max(m.table.Cursor(), 0)
	m.rows = rows
	m.table = m.laidOut()
	m.keys = keys
	if len(keys) == 0 {
		return m
	}
	if i := slices.Index(keys, at); had && i >= 0 {
		return m.withCursor(i)
	}
	return m.withCursor(min(prev, len(keys)-1))
}

// cursorKey is the views.RowKey of the row under the cursor, if any.
func (m Model) cursorKey() (string, bool) {
	c := m.table.Cursor()
	if c < 0 || c >= len(m.keys) {
		return "", false
	}
	return m.keys[c], true
}

func (m Model) sortValue(u usage) int64 {
	if m.sort == sortMemory {
		return u.mem
	}
	return u.cpu
}

// usages are the rows of the last answer. Names are made inert in the
// cells at draw time (sanitize.Cell); keys and tie breaks stay raw.
func (m Model) usages() []usage {
	if m.mode == modeNodes {
		out := make([]usage, 0, len(m.nodes))
		for _, n := range m.nodes {
			out = append(out, usage{
				key: views.RowKey("", n.Name), cpu: n.CPUMilli, mem: n.MemBytes, tieBreak: n.Name,
				cells: table.Row{sanitize.Cell(n.Name), k8s.FormatCPU(n.CPUMilli), k8s.FormatMemory(n.MemBytes)},
			})
		}
		return out
	}
	showNamespace := m.namespace == ""
	out := make([]usage, 0, len(m.pods))
	for _, p := range m.pods {
		cells := make(table.Row, 0, 4)
		if showNamespace {
			cells = append(cells, sanitize.Cell(p.Namespace))
		}
		cells = append(cells, sanitize.Cell(p.Name), k8s.FormatCPU(p.CPUMilli), k8s.FormatMemory(p.MemBytes))
		key := views.RowKey(p.Namespace, p.Name)
		out = append(out, usage{key: key, cpu: p.CPUMilli, mem: p.MemBytes, tieBreak: key, cells: cells})
	}
	return out
}

// View renders the table or a placeholder. Metrics-server can be missing
// (a k3s server started with --disable=metrics-server, a bare cluster), so
// when the fetch fails we hint at the cause rather than show a raw error.
func (m Model) View() string {
	if m.client == nil {
		return styles.Warn.Render("no kubeconfig")
	}
	if !m.loaded {
		return styles.Hint.Render("loading metrics…")
	}
	if m.health.Failed() {
		return styles.Warn.Render(failureOf(m.health.Err(), m.distro, m.session).body)
	}
	if len(m.table.Rows()) == 0 {
		return styles.Hint.Render(m.noRowsText())
	}
	if banner := m.health.Banner(); banner != "" {
		return lipgloss.JoinVertical(lipgloss.Left, banner, m.table.View())
	}
	return m.table.View()
}

// noRowsText is what an answer without rows means. metrics-server lists
// only pods that run, so pods that crash, wait or have completed never
// show however long one waits; nodes all show once it has scraped them.
func (m Model) noRowsText() string {
	const running = " reports metrics · only running pods do"
	switch {
	case m.mode == modeNodes:
		return "no node metrics yet (give metrics-server a few seconds)"
	case m.namespace == "":
		return "no pod" + running
	}
	return "no pod in " + sanitize.Line(m.namespace) + running
}

// tableHeight is the body less the stale banner's line.
func (m Model) tableHeight() int {
	if m.health.Stale() {
		return m.bodyH - 1
	}
	return m.bodyH
}
