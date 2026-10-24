//go:build cluster

package tui

import (
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/dashboard"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/deployments"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/events"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/namespaces"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/nodes"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/pods"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/services"
)

// TestGateRowCommands walks every row of every list in all namespaces and
// of every dashboard panel, presses each key that leads somewhere, and runs
// the footer of where it leads: describe (Enter), YAML (o), and logs (l)
// through the container picker, the tail prompt and the logs view. Exec
// (e) is listed as not run.
func TestGateRowCommands(t *testing.T) {
	r := newGateRig(t)
	var shown kubectltest.Shown
	var sets []podSet
	clock := asynctest.NewClock(time.Now())
	lists := []struct {
		name string
		view views.View
		keys []string
	}{
		{viewPods, pods.New(r.client, "", pods.WithClock(clock)), []string{"enter", "l", "e"}},
		{viewDeployments, deployments.New(r.client, "", deployments.WithClock(clock)), []string{"enter", "l"}},
		{viewServices, services.New(r.client, "", services.WithClock(clock)), []string{"enter", "l"}},
		{viewNodes, nodes.New(r.client, nodes.WithClock(clock)), []string{"enter"}},
		{viewNamespaces, namespaces.New(r.client, namespaces.WithClock(clock)), nil},
		{viewEvents, events.New(r.client, "", events.WithClock(clock)), []string{"enter"}},
	}
	for _, l := range lists {
		v := r.load(t, l.view)
		rows := r.eachRow(t, v, func(row views.View, ref views.ResourceRef) {
			r.addRequest(t, &shown, &sets, l.name+" o on "+refLabel(ref), views.YAMLRequestMsg{Ref: ref})
			for _, k := range l.keys {
				for _, msg := range r.press(t, row, k) {
					r.addRequest(t, &shown, &sets, l.name+" "+k+" on "+refLabel(ref), msg)
				}
			}
		})
		t.Logf("%s: %d rows", l.name, rows)
		_ = v.Close()
	}
	r.addDashboardRows(t, &shown, &sets)
	r.gate.RunAll(t, &shown)
	r.checkPodSets(t, sets)
}

// load starts v the way the root does and lets its first list land.
func (r gateRig) load(t *testing.T, v views.View) views.View {
	t.Helper()
	v, _ = tuitest.DriveWith(t, tuitest.Driver{CmdTimeout: gateLoad}, v, tuitest.Resize(220, 60))
	v, _ = tuitest.InitWith(t, tuitest.Driver{CmdTimeout: gateLoad}, v)
	return v
}

// press drives key on v until it settles and returns the requests and
// status messages it produced.
func (r gateRig) press(t *testing.T, v views.View, key string) []tea.Msg {
	t.Helper()
	_, msgs := tuitest.DriveWith(t, tuitest.Driver{CmdTimeout: gateLoad}, v, tuitest.Press(key))
	return msgs
}

// eachRow calls visit with v standing on each of its rows, first to last,
// and returns how many there were. The cursor moves with down until the
// selected object repeats. A first row that is no object (the namespaces'
// <all>) is stepped over.
func (r gateRig) eachRow(t *testing.T, v views.View, visit func(views.View, views.ResourceRef)) int {
	t.Helper()
	sel, ok := v.(views.Selection)
	if !ok {
		t.Fatalf("%s has no rows to select", v.Title())
	}
	if _, ok := sel.Selected(); !ok {
		v, _ = v.Update(tuitest.Press("down"))
		sel = v.(views.Selection)
	}
	seen := map[views.ResourceRef]bool{}
	for {
		ref, ok := sel.Selected()
		if !ok || seen[ref] {
			break
		}
		seen[ref] = true
		visit(v, ref)
		v, _ = v.Update(tuitest.Press("down"))
		sel = v.(views.Selection)
	}
	if len(seen) == 0 {
		t.Fatalf("%s listed no rows: is make demo up?", v.Title())
	}
	return len(seen)
}

// addRequest adds the footer of where msg leads: the view or prompt the
// root opens for it, and further for prompts.
func (r gateRig) addRequest(t *testing.T, shown *kubectltest.Shown, sets *[]podSet, source string, msg tea.Msg) {
	t.Helper()
	switch msg := msg.(type) {
	case views.DescribeRequestMsg:
		shown.AddObject(t, source, gateUpdate(r.root(), msg).activeCommand(), r.exists(views.ResourceRef(msg)))
	case views.YAMLRequestMsg:
		shown.AddObject(t, source, gateUpdate(r.root(), msg).activeCommand(), r.exists(msg.Ref))
	case views.ContainerPromptRequestMsg:
		r.addPicker(t, shown, sets, source, msg)
	case views.TailPromptRequestMsg:
		r.addTail(t, shown, sets, source, msg)
	case views.LogsRequestMsg:
		r.addLogsView(t, shown, sets, source, msg)
	case views.ExecRequestMsg:
		c, err := views.ExecCommand(msg)
		if err != nil {
			t.Errorf("%s: exec %s/%s: %v", source, msg.Namespace, msg.Pod, err)
			return
		}
		shown.AddSkip(t, source, c, "kubectl exec -it hands the terminal to a shell in the container")
	case views.StatusMsg:
		t.Logf("%s: status %q", source, msg.Text)
	}
}

// addDashboardRows walks the dashboard the way a user does: a panel by its
// number, zoomed so every row shows, then down row by row, with Enter and
// l on each and s on the top pods panel.
func (r gateRig) addDashboardRows(t *testing.T, shown *kubectltest.Shown, sets *[]podSet) {
	t.Helper()
	clock := asynctest.NewClock(time.Now())
	root := r.root(WithDashboardOptions(dashboard.WithTicker(clock), dashboard.WithFrames(asynctest.Instant{})))
	d := r.load(t, root.current)
	// The second refresh asks what the first found the cluster has.
	d, _ = tuitest.DriveWith(t, tuitest.Driver{CmdTimeout: gateLoad}, d, tuitest.Press("r"))
	defer func() { _ = d.Close() }()
	for p := range 8 {
		keys := []string{strconv.Itoa(p)}
		if p > 0 {
			keys = append(keys, "z")
		}
		r.walkPanel(t, shown, sets, p, r.keys(t, d, keys...))
		if p == 7 {
			r.walkPanel(t, shown, sets, p, r.keys(t, d, "7", "z", "s"))
		}
	}
}

// walkPanel adds the footer of every row of the focused panel, and of
// what Enter and l lead to on it.
func (r gateRig) walkPanel(t *testing.T, shown *kubectltest.Shown, sets *[]podSet, panel int, d views.View) {
	t.Helper()
	source := "dashboard panel " + strconv.Itoa(panel)
	shown.Add(t, source, d.Command())
	var last string
	for range 200 {
		d = r.keys(t, d, "down")
		ref, _ := d.(views.Selection).Selected()
		at := refLabel(ref) + " " + d.Command().Display()
		if at == last {
			return
		}
		last = at
		r.addDashboardRow(t, shown, sets, source+" row "+refLabel(ref), d, ref)
	}
	t.Fatalf("%s: the cursor never reached the last row", source)
}

func (r gateRig) addDashboardRow(t *testing.T, shown *kubectltest.Shown, sets *[]podSet, source string, d views.View, ref views.ResourceRef) {
	t.Helper()
	if ref.Name != "" {
		shown.AddObject(t, source, d.Command(), r.exists(ref))
	} else {
		shown.Add(t, source, d.Command())
	}
	for _, k := range []string{"enter", "l"} {
		for _, msg := range r.press(t, d, k) {
			r.addRequest(t, shown, sets, source+" "+k, msg)
		}
	}
}

// keys drives each key on v in turn and returns the settled view.
func (r gateRig) keys(t *testing.T, v views.View, names ...string) views.View {
	t.Helper()
	for _, k := range names {
		v, _ = tuitest.DriveWith(t, tuitest.Driver{CmdTimeout: gateLoad}, v, tuitest.Press(k))
	}
	return v
}

// exists reports whether ref is still in the cluster (kubectltest.Exists).
func (r gateRig) exists(ref views.ResourceRef) func() bool {
	return kubectltest.Exists(r.client.Clientset, ref.Kind, ref.Namespace, ref.Name)
}

func refLabel(ref views.ResourceRef) string {
	switch {
	case ref.Name == "":
		return "(no object)"
	case ref.Namespace == "":
		return ref.Kind + "/" + ref.Name
	}
	return ref.Kind + "/" + ref.Namespace + "/" + ref.Name
}
