package pods

import (
	"charm.land/bubbles/v2/table"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/columns"
)

// specs are the columns of `kubectl get pods`. STATUS and RESTARTS keep
// what kubectl prints for them ("Init:CrashLoopBackOff", "241 (4m32s
// ago)") while NAME and NAMESPACE give way; NAME is cut in the middle, so
// the pods of one ReplicaSet keep the suffix that tells them apart. On the
// narrowest screens RESTARTS, AGE, READY and NAMESPACE leave, in that
// order.
func specs(showNamespace bool) []columns.Spec {
	out := make([]columns.Spec, 0, 6)
	if showNamespace {
		out = append(out, columns.Spec{Title: "NAMESPACE", Min: 9, Flex: 1, Drop: 1})
	}
	return append(out,
		columns.Spec{Title: "NAME", Min: 16, Flex: 2, Cut: columns.CutMiddle},
		columns.Spec{Title: "READY", Min: 5, Drop: 2},
		columns.Spec{Title: "STATUS", Min: 7},
		columns.Spec{Title: "RESTARTS", Min: 8, Drop: 4},
		columns.Spec{Title: "AGE", Min: 5, Drop: 3},
	)
}

// laidOut is the table with the shown pods laid out for the screen.
func (m Model) laidOut() table.Model {
	showNamespace := m.namespace == ""
	return columns.Apply(m.table, m.width, specs(showNamespace), toRows(m.shown, showNamespace))
}

// toRows renders pods as `kubectl get pods` prints them. Cluster text is
// made inert here, at draw time (sanitize.Cell); the pods behind the rows
// keep their raw names, so every action still targets the listed pod.
func toRows(pods []k8s.Pod, showNamespace bool) []table.Row {
	rows := make([]table.Row, 0, len(pods))
	for _, p := range pods {
		row := make(table.Row, 0, 6)
		if showNamespace {
			row = append(row, sanitize.Cell(p.Namespace))
		}
		rows = append(rows, append(row,
			sanitize.Cell(p.Name),
			p.Ready,
			sanitize.Cell(p.Status),
			p.RestartsText,
			duration.HumanDuration(p.Age),
		))
	}
	return rows
}
