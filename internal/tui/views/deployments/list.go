package deployments

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/async"
	"github.com/LywwKkA-aD/k4s/internal/tui/columns"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// list fetches the deployments under the poller's Token. A poll (the first
// load, a tick, a restore) passes k8s.FromCache; r is the user asking for
// the truth now, a consistent read.
func (m Model) list(opts ...k8s.ListOption) tea.Cmd {
	c, ns := m.client, m.namespace
	return async.Run(m.poll.Token(), m.poll.Timeout(), func(ctx context.Context) ([]k8s.Deployment, error) {
		return c.ListDeployments(ctx, ns, opts...)
	})
}

func (m Model) onTick(msg async.TickMsg) (Model, tea.Cmd) {
	var due bool
	if m.poll, due = m.poll.Due(msg); !due {
		return m, nil
	}
	return m, m.list(k8s.FromCache())
}

// onList folds a list reply in. The poller arms the next tick; an error
// keeps the old rows under a stale banner and is said once.
func (m Model) onList(msg async.Result[[]k8s.Deployment]) (Model, tea.Cmd) {
	if !m.poll.Accept(msg.Token) {
		return m, nil
	}
	if next, cmd, ok := m.fallBack(msg.Err); ok {
		return next, cmd
	}
	var arm, said tea.Cmd
	m.poll, arm = m.poll.Done(msg.Token, msg.Err)
	m.health, said = m.health.Fold(msg.Err)
	m.loaded = true
	m.table = columns.WithHeight(m.table, max(m.tableHeight(), minTableRows))
	if msg.Err != nil {
		return m, tea.Batch(arm, said)
	}
	m.raw = msg.Value
	m, gone := m.withRows().settleRestore()
	return m, tea.Batch(arm, said, gone)
}

// feedFilter hands a key press or a paste to the open filter and refilters
// the rows. It reports false when the filter is closed or let the key pass.
func (m Model) feedFilter(msg tea.Msg) (Model, tea.Cmd, bool) {
	if !m.filter.IsOpen() {
		return m, nil, false
	}
	var cmd tea.Cmd
	var consumed bool
	m.filter, cmd, consumed = m.filter.Update(msg)
	if consumed {
		m = m.withRows()
	}
	return m, cmd, consumed
}

// withRows narrows raw by the filter into the table. The cursor stays on
// its deployment while that row is shown; otherwise it keeps its index,
// clamped to the rows.
func (m Model) withRows() Model {
	at, had := m.cursorKey()
	shown := m.visible()
	m.shown = shown
	m.table = m.laidOut()
	m.table = columns.WithHeight(m.table, max(m.tableHeight(), minTableRows))
	cursor := max(m.table.Cursor(), 0)
	if i := indexOf(shown, at); had && i >= 0 {
		cursor = i
	}
	return m.withCursor(cursor)
}

// withCursor puts the cursor on row i through the table's own scrolling,
// from the top: SetCursor alone can select a row below the screen.
func (m Model) withCursor(i int) Model {
	if i == m.table.Cursor() {
		return m
	}
	m.table.GotoTop()
	m.table.MoveDown(max(i, 0))
	return m
}

func (m Model) visible() []k8s.Deployment {
	if !m.filter.Active() {
		return m.raw
	}
	out := make([]k8s.Deployment, 0, len(m.raw))
	for _, d := range m.raw {
		if m.filter.Match(d.Name, d.Namespace) {
			out = append(out, d)
		}
	}
	return out
}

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
	return h
}

// selected is the deployment under the cursor.
func (m Model) selected() (k8s.Deployment, bool) {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.shown) {
		return k8s.Deployment{}, false
	}
	return m.shown[i], true
}

// cursorKey is the views.RowKey of the row under the cursor.
func (m Model) cursorKey() (string, bool) {
	d, ok := m.selected()
	if !ok {
		return "", false
	}
	return views.RowKey(d.Namespace, d.Name), true
}

func indexOf(items []k8s.Deployment, rowKey string) int {
	return slices.IndexFunc(items, func(d k8s.Deployment) bool {
		return views.RowKey(d.Namespace, d.Name) == rowKey
	})
}

// specs are the columns of `kubectl get deployments`. NAME and NAMESPACE
// give way first; on the narrowest screens UP-TO-DATE, AVAILABLE, AGE and
// NAMESPACE leave, in that order.
func specs(showNamespace bool) []columns.Spec {
	out := make([]columns.Spec, 0, 6)
	if showNamespace {
		out = append(out, columns.Spec{Title: "NAMESPACE", Min: 9, Flex: 1, Drop: 1})
	}
	return append(out,
		columns.Spec{Title: "NAME", Min: 16, Flex: 2},
		columns.Spec{Title: "READY", Min: 5},
		columns.Spec{Title: "UP-TO-DATE", Min: 10, Drop: 4},
		columns.Spec{Title: "AVAILABLE", Min: 9, Drop: 3},
		columns.Spec{Title: "AGE", Min: 5, Drop: 2},
	)
}

// laidOut is the table with the shown deployments laid out for the
// screen.
func (m Model) laidOut() table.Model {
	showNamespace := m.namespace == ""
	return columns.Apply(m.table, m.width, specs(showNamespace), toRows(m.shown, showNamespace))
}

// toRows renders deployments as `kubectl get deploy` prints them, names
// made inert at draw time (sanitize.Cell); shown keeps the raw ones.
func toRows(items []k8s.Deployment, showNamespace bool) []table.Row {
	rows := make([]table.Row, 0, len(items))
	for _, d := range items {
		row := make(table.Row, 0, 6)
		if showNamespace {
			row = append(row, sanitize.Cell(d.Namespace))
		}
		rows = append(rows, append(row,
			sanitize.Cell(d.Name),
			fmt.Sprintf("%d/%d", d.Ready, d.Replicas),
			strconv.Itoa(int(d.UpToDate)),
			strconv.Itoa(int(d.Available)),
			duration.HumanDuration(d.Age),
		))
	}
	return rows
}
