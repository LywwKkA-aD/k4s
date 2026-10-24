package dashboard

import "github.com/LywwKkA-aD/k4s/internal/tui/views"

// Selected implements views.Selection: the object of the row under the
// cursor, so o opens its YAML. That is a row Enter describes: a pod,
// wherever it is listed, or a node or workload, placed in its namespace.
// The banner, a panel, the node chart, a summary line, a row of no object
// and one whose object is gone have none; NoSelection says why.
func (m Model) Selected() (views.ResourceRef, bool) {
	f := m.mem.focus
	r, ok := f.selected(m.rows(f.panel))
	if !ok || !describable(r) {
		return views.ResourceRef{}, false
	}
	return views.ResourceRef{Kind: r.target.Kind, Namespace: r.target.Namespace, Name: r.target.Name}, true
}

// ShownNamespace is the namespace the dashboard lists when it is not the
// one it was asked for: the context's, after RBAC refused every namespace
// (the verdict says so). The root's header shows it.
func (m Model) ShownNamespace() (string, bool) {
	s := m.mem.snap.Scope
	return s.Namespace, s.Fallback
}

// NoSelection is why Selected has no object, for the root's status: no
// row, a row whose object is gone, or a row that stands for many objects
// or none (the jobs and cron lines, a summary line), whose command y
// still copies.
func (m Model) NoSelection() string {
	f := m.mem.focus
	r, ok := f.selected(m.rows(f.panel))
	switch {
	case !ok:
		return "no row selected"
	case r.gone:
		return goneObject(r.target)
	case describable(r):
		return ""
	}
	return "no single object for this row · y copies its command"
}
