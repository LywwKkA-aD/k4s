package tui

import "github.com/LywwKkA-aD/k4s/internal/tui/views"

// unselected is a views.Selection that can say why it has no object for
// o, such as a dashboard row that stands for many objects. The root asks
// it before it falls back to its own words.
type unselected interface {
	NoSelection() string
}

// rowNouns name a list's rows as its own row keys do when no row is
// under the cursor ("no pod selected").
var rowNouns = map[string]string{
	viewPods:        "pod",
	viewDeployments: "deployment",
	viewServices:    "service",
	viewNamespaces:  "namespace",
	viewEvents:      "event",
	viewNodes:       "node",
}

// noSelection is why o found no object in v: the view's own words, else
// those of its other row keys, else "no row selected".
func noSelection(v views.View) string {
	if u, ok := v.(unselected); ok {
		if why := u.NoSelection(); why != "" {
			return why
		}
	}
	if noun, ok := rowNouns[v.Title()]; ok {
		return "no " + noun + " selected"
	}
	return "no row selected"
}
