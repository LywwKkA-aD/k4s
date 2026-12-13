//go:build cluster

package tui

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/LywwKkA-aD/k4s/internal/cli"
	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
	"github.com/LywwKkA-aD/k4s/internal/tui/overlay"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// The cluster gate (make test-cluster) runs every command a footer shows
// against make demo. The commands come from the root and the views as k4s
// builds them: the root is fed with Update alone and its footer read as
// activeCommand, so no view on it loads or streams; the lists that must
// load to have rows are built with manual clocks (gate_rows_cluster_test.go).

// gateScopes are the scopes the gate lists in: all namespaces and each
// namespace make demo seeds.
var gateScopes = []string{"", "k4s-demo", "k4s-broken", "kube-system"}

// gateLoad bounds one load of a list from the cluster.
const gateLoad = 30 * time.Second

// gateRig is the cluster, the gate that runs commands against it, and the
// root model of `k4s --kubeconfig <file> --context <name>` on it.
type gateRig struct {
	path   string
	client *k8s.Client
	gate   *kubectltest.Gate
	home   string
}

func newGateRig(t *testing.T) gateRig {
	t.Helper()
	path := kubectltest.ClusterKubeconfig(t)
	client, err := k8s.LoadFromKubeconfig(path)
	if err != nil {
		t.Fatalf("load %s: %v", kubectltest.EnvKubeconfig, err)
	}
	r := gateRig{path: path, client: client, home: t.TempDir()}
	// The gate decorates as the root does, so what it runs is the footer.
	r.gate = kubectltest.NewGate(t, kubectltest.Config{Session: r.root().kubectlSession})
	return r
}

// root is a fresh root model on the cluster. Its own kubectl runs get a
// throwaway HOME, so no cache or config of the developer's is touched.
func (r gateRig) root(opts ...Option) Model {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + r.home}
	all := slices.Concat([]Option{
		WithFlags(cli.Options{Kubeconfig: r.path, Context: r.client.Context}),
		WithRunnerConfig(kubectl.RunnerConfig{Environ: func() []string { return slices.Clone(env) }}),
	}, opts)
	return newModel(r.client, nil, all...)
}

// ctx is a context bounded for one look at the cluster.
func (r gateRig) ctx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), gateLoad)
	t.Cleanup(cancel)
	return ctx
}

// gateUpdate feeds msg to m with Update alone: the Cmd it returns is not
// run, so nothing loads or streams.
func gateUpdate(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

// gateKeys feeds key presses to m, and to the view or overlay that has
// the keys, with Update alone.
func gateKeys(m Model, names ...string) Model {
	for _, k := range names {
		m = gateUpdate(m, tuitest.Press(k))
	}
	return m
}

func scopeLabel(ns string) string {
	if ns == "" {
		return "-A"
	}
	return "-n " + ns
}

// listViews are the views the command bar opens by name.
var listViews = []string{viewPods, viewDeployments, viewServices, viewEvents, viewTop, viewNamespaces, viewNodes, viewContexts, viewDashboard}

// TestGateListCommands runs the footer of every list view in every
// scope, with each toggle that changes it: W on events, n and s on top.
func TestGateListCommands(t *testing.T) {
	r := newGateRig(t)
	var shown kubectltest.Shown
	for _, ns := range gateScopes {
		base := r.root().enterNamespace(ns)
		for _, name := range listViews {
			r.addFooter(t, &shown, name+" "+scopeLabel(ns), base.replaceView(name), ns)
		}
		r.addFooter(t, &shown, "events W "+scopeLabel(ns), gateKeys(base.replaceView(viewEvents), "W"), ns)
		for _, keys := range [][]string{{"s"}, {"n"}, {"n", "s"}} {
			r.addFooter(t, &shown, "top "+scopeLabel(ns)+" keys "+keys[0], gateKeys(base.replaceView(viewTop), keys...), ns)
		}
	}
	r.addForwards(t, &shown)
	r.gate.RunAll(t, &shown)
}

// addFooter adds m's footer command, as documented to fail where kubectl
// refuses it in this cluster state: top pods where no pod reports metrics.
func (r gateRig) addFooter(t *testing.T, shown *kubectltest.Shown, source string, m Model, ns string) {
	t.Helper()
	c := m.activeCommand()
	if m.current.Title() == viewTop && slices.Contains(c.Args, "pods") && r.noPodMetrics(t, ns) {
		shown.AddFailing(t, source, c, kubectltest.FailNoPodMetrics)
		return
	}
	shown.Add(t, source, c)
}

// noPodMetrics reports pods in ns of which none reports metrics: kubectl
// top pods refuses such a namespace.
func (r gateRig) noPodMetrics(t *testing.T, ns string) bool {
	t.Helper()
	pods, err := r.client.ListPods(r.ctx(t), ns)
	if err != nil {
		t.Fatalf("list pods %s: %v", scopeLabel(ns), err)
	}
	metrics, err := r.client.ListPodMetrics(r.ctx(t), ns)
	if err != nil {
		t.Fatalf("pod metrics %s: %v", scopeLabel(ns), err)
	}
	return len(pods) > 0 && len(metrics) == 0
}

// addForwards adds the forwards view's row: a port-forward, saved (to the
// test's own state directory) but never started.
func (r gateRig) addForwards(t *testing.T, shown *kubectltest.Shown) {
	t.Helper()
	m := r.root()
	req := views.ForwardRequestMsg{Kind: "service", Namespace: "k4s-demo", Name: "nginx"}
	if _, _, err := startForward(m.forwardMgr, currentContextName(r.client), overlay.ForwardChosenMsg{Request: req, Local: 18080, Remote: 80}); err != nil {
		t.Fatalf("save forward: %v", err)
	}
	for _, f := range m.forwardMgr.State().Forwards {
		t.Cleanup(func() { _ = m.forwardMgr.Remove(f.ID) })
	}
	shown.AddSkip(t, "forwards row", m.switchTo(viewForwards).activeCommand(),
		"port-forward binds a local port and runs until stopped; k4s runs it in-process")
}

// TestGateRootCommands runs the commands the root itself puts in the
// footer: the login confirm's `kubectl version`. The interactive ones are
// listed as not run.
func TestGateRootCommands(t *testing.T) {
	r := newGateRig(t)
	var shown kubectltest.Shown
	login := gateUpdate(r.root(), loginProbeMsg{context: r.client.Context, err: apierrors.NewUnauthorized("token expired")})
	if login.overlay == nil {
		t.Fatal("an unauthorized probe opened no login confirm")
	}
	shown.Add(t, "login confirm", login.activeCommand())
	shown.AddSkip(t, "status after a missing shell", debugCommand(views.ExecRequestMsg{Namespace: "k4s-demo", Pod: "web-with-sidecar", Container: "web"}),
		"kubectl debug adds an ephemeral container to the pod and opens an interactive shell")
	r.gate.RunAll(t, &shown)
}
