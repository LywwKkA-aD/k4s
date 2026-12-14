package forwards

import (
	"fmt"
	"time"

	"charm.land/bubbles/v2/table"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/LywwKkA-aD/k4s/internal/forwards"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/columns"
)

// specs are the forwards' columns. The ports are never cut and a pod
// name is cut in the middle; DETAIL takes what is left. A narrow screen
// drops KIND, DETAIL and NAMESPACE, in that order.
var specs = []columns.Spec{
	{Title: "STATUS", Min: 8},
	{Title: "KIND", Min: 4, Drop: 3},
	{Title: "NAMESPACE", Min: 9, Flex: 1, Drop: 1},
	{Title: "NAME", Min: 12, Flex: 2, Cut: columns.CutMiddle},
	{Title: "LOCAL → REMOTE", Min: 14},
	{Title: "DETAIL", Min: 12, Flex: 2, Drop: 2},
}

// laidOut is the table with the shown rows laid out for the screen.
func (m Model) laidOut() table.Model {
	return columns.Apply(m.table, m.width, specs, m.rows)
}

// show replaces the rows with list. The cursor stays on the forward it was
// on while that forward is listed, else on the same index, clamped.
func (m *Model) show(list []forwards.Active) {
	prev, _ := m.selected()
	rows := make([]table.Row, 0, len(list))
	cursor := max(m.table.Cursor(), 0)
	now := m.now()
	for i, a := range list {
		rows = append(rows, rowFor(a, now))
		if prev.Forward.ID != "" && a.Forward.ID == prev.Forward.ID {
			cursor = i
		}
	}
	m.shown, m.rows = list, rows
	m.table = m.laidOut()
	if cursor != m.table.Cursor() {
		// Through the table's own scrolling: SetCursor alone can select a
		// row below the screen, and leaves -1 once the table was empty.
		m.table.GotoTop()
		m.table.MoveDown(cursor)
	}
}

// WithCursorOn returns m with the cursor on the forward id, when it is
// listed: the root opens the view on the forward the user just started,
// which may sort after older ones.
func (m Model) WithCursorOn(id string) Model {
	for i, a := range m.shown {
		if a.Forward.ID == id {
			// Through the table's own scrolling, as show does: SetCursor
			// alone can select a row below the screen.
			m.table.GotoTop()
			m.table.MoveDown(i)
			return m
		}
	}
	return m
}

// selected is the forward under the cursor, as shown.
func (m Model) selected() (forwards.Active, bool) {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.shown) {
		return forwards.Active{}, false
	}
	return m.shown[i], true
}

// rowFor lays out one forward as of now. Names come from the state file and
// errors from the cluster, so every cell is made inert (sanitize.Cell).
func rowFor(a forwards.Active, now time.Time) table.Row {
	return table.Row{
		a.Status.String(),
		sanitize.Cell(a.Forward.Kind),
		sanitize.Cell(a.Forward.Namespace),
		sanitize.Cell(a.Forward.Name),
		ports(a.Forward),
		detail(a, now),
	}
}

// detail is the latest connection failure of a forward and how long ago it
// was, else the error a failed forward hit, or asks the user to confirm a
// forward saved before k4s recorded which cluster it was for. A failure
// the kubelet reports ends the session as "lost connection to pod", so
// the connection's own reason is the one worth the cell.
func detail(a forwards.Active, now time.Time) string {
	switch {
	case a.TunnelErr != "":
		return fmt.Sprintf("last error: %s · %s ago", sanitize.Cell(a.TunnelErr), duration.HumanDuration(now.Sub(a.TunnelErrAt)))
	case a.Err != nil:
		return sanitize.Cell(a.Err.Error())
	case a.Unbound:
		return forwards.UnknownCluster
	}
	return ""
}

func ports(f forwards.Forward) string {
	return fmt.Sprintf("%d → %d", f.LocalPort, f.RemotePort)
}

// target names a forward the way kubectl port-forward does: kind/name.
func target(f forwards.Forward) string {
	return f.Kind + "/" + f.Name
}

// portForwardCmd is `kubectl port-forward -n <ns> <kind>/<name> <l>:<r>`.
// It does what k4s does: a service port maps to its targetPort on one
// ready pod, as in kubectl. The Manager admits only names kubectl accepts.
func portForwardCmd(f forwards.Forward) kubectl.Cmd {
	return kubectl.New("port-forward", "-n", f.Namespace, target(f),
		fmt.Sprintf("%d:%d", f.LocalPort, f.RemotePort))
}
