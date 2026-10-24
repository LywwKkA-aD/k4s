package namespaces

import (
	"time"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/columns"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
)

// tableHeight is the body less the lines above the table: the filter bar
// and the stale banner.
func (m Model) tableHeight() int {
	h := m.bodyH
	if m.filter.Active() {
		h--
	}
	if m.health.Stale() {
		h--
	}
	if m.prompt.on {
		h -= 2 // the refusal and the prompt
	}
	return h
}

// feedFilter hands a key press or a paste to the open filter and refilters
// the rows. consumed is false when the filter is closed or let the key pass.
func (m Model) feedFilter(msg tea.Msg) (Model, tea.Cmd, bool) {
	if !m.filter.IsOpen() {
		return m, nil, false
	}
	var cmd tea.Cmd
	var consumed bool
	m.filter, cmd, consumed = m.filter.Update(msg)
	if !consumed {
		return m, cmd, false
	}
	return m.withRows(), cmd, true
}

// withRows rebuilds the visible rows. The synthetic "<all>" row is kept
// regardless of the filter — it is the user's escape hatch to reset the
// active namespace and is not a "real" namespace they would want to filter
// out by name.
func (m Model) withRows() Model {
	items := m.raw
	if m.filter.Active() {
		items = make([]k8s.Namespace, 0, len(m.raw))
		for _, n := range m.raw {
			if m.filter.Match(n.Name) {
				items = append(items, n)
			}
		}
	}
	m.shown = items
	m.table = m.laidOut()
	m.table = columns.WithHeight(m.table, max(m.tableHeight(), minTableRows))
	return m
}

// specs are the columns of `kubectl get namespaces`.
var specs = []columns.Spec{
	{Title: "NAME", Min: 12, Flex: 1},
	{Title: "STATUS", Min: 6},
	{Title: "AGE", Min: 5},
}

// laidOut is the table with the shown rows laid out for the screen.
func (m Model) laidOut() table.Model {
	return columns.Apply(m.table, m.width, specs, toRows(m.shown, m.now()))
}

// onCurrent puts the cursor on the session's namespace once, after the
// first list a Restore did not place the cursor for. A namespace not in
// that list (gone, filtered out) leaves it on <all>, and later lists do
// not try again: by then the cursor is the user's.
func (m Model) onCurrent() Model {
	if m.placed {
		return m
	}
	m.placed = true
	if m.current == "" {
		return m
	}
	for i, n := range m.shown {
		if n.Name == m.current {
			return m.withCursor(i + 1)
		}
	}
	return m
}

// rowName is the raw name behind table row i: allRowName for the <all>
// row, ok false past the rows. The rows hold cleaned text, so nothing
// reads a name back from a cell.
func (m Model) rowName(i int) (string, bool) {
	switch {
	case i == 0:
		return allRowName, true
	case i > 0 && i <= len(m.shown):
		return m.shown[i-1].Name, true
	}
	return "", false
}

// cursorName is rowName of the row under the cursor.
func (m Model) cursorName() (string, bool) {
	return m.rowName(m.table.Cursor())
}

// toRows renders the <all> row, then items, each cell made inert at draw
// time (sanitize.Cell). AGE counts back from now as kubectl prints it; a
// namespace the view only knows by name has none.
func toRows(items []k8s.Namespace, now time.Time) []table.Row {
	rows := make([]table.Row, 0, len(items)+1)
	rows = append(rows, table.Row{allRowName, "", ""})
	for _, n := range items {
		age := ""
		if !n.Age.IsZero() {
			age = duration.HumanDuration(now.Sub(n.Age.Time))
		}
		rows = append(rows, table.Row{sanitize.Cell(n.Name), sanitize.Cell(string(n.Status)), age})
	}
	return rows
}

// View renders the table or a placeholder.
func (m Model) View() string {
	if m.client == nil {
		return styles.Warn.Render("no kubeconfig")
	}
	if !m.loaded {
		return styles.Hint.Render("loading namespaces…")
	}
	if m.prompt.on {
		return m.promptView()
	}
	if m.health.Failed() {
		return styles.Warn.Render("namespaces unavailable: " + m.health.Text(m.session))
	}
	body := m.table.View()
	above := make([]string, 0, 3)
	if m.filter.Active() {
		above = append(above, m.filter.View())
	}
	if banner := m.health.Banner(); banner != "" {
		above = append(above, banner)
	}
	if len(above) == 0 {
		return body
	}
	return lipgloss.JoinVertical(lipgloss.Left, append(above, body)...)
}
