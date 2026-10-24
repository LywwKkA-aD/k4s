//go:build cluster

package dash

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	kcmd "github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
)

// gateScopes are the scopes the gate lists the cluster in: all namespaces
// and each namespace make demo seeds.
var gateScopes = []string{"", "k4s-demo", "k4s-broken", "kube-system"}

// TestGateSnapshotCommands runs, against make demo, every command a live
// snapshot carries in any scope: each panel's, each row's, the next
// suggestions and the command of the day, plus the commands the same
// snapshot would carry were every source denied or the metrics API absent,
// and every curated command of the day the cluster can run:
//
//	make test-cluster
func TestGateSnapshotCommands(t *testing.T) {
	path := kubectltest.ClusterKubeconfig(t)
	client, err := k8s.LoadFromKubeconfig(path)
	if err != nil {
		t.Fatalf("load %s: %v", kubectltest.EnvKubeconfig, err)
	}
	gate := kubectltest.NewGate(t, kubectltest.Config{Session: kubectltest.PinnedSession(path, client.Context)})
	c := collector{t: t, shown: &kubectltest.Shown{}, client: client}
	var env Env
	for _, ns := range gateScopes {
		snap := liveSnapshot(t, client, ns)
		if ns == "" {
			env = envOf(snap)
		}
		label := "dashboard " + scopeLabel(ns)
		fails := documentedFailures(snap)
		c.addSnapshot(label, snap, fails)
		c.addSnapshot(label+" (every source denied)", withLedger(snap, StateForbidden), fails)
		c.addSnapshot(label+" (every source absent)", withLedger(snap, StateAbsent), fails)
		c.addSuggestions(label+" (LoadBalancers pending)", suggest(Snapshot{
			Cluster: ClusterPanel{Network: NetworkRow{PendingObjects: pendingLoadBalancers(allPending(snap.st))}},
		}))
		c.addProbes(label, ns)
	}
	c.addDaily(env)
	t.Logf("cluster offers metrics %v, k3s %v, etcd %v", env.Metrics, env.K3s, env.Etcd)
	gate.RunAll(t, c.shown)
}

// liveSnapshot fetches every endpoint twice, as r does: the second fetch
// asks what the first learned the cluster has (metrics, k3s, etcd).
func liveSnapshot(t *testing.T, client *k8s.Client, ns string) Snapshot {
	t.Helper()
	src, err := NewSource(client)
	if err != nil {
		t.Fatalf("dashboard source: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	fetcher := NewFetcher(src)
	focus := Focus{Active: true, TopPods: true}
	snap := NewSnapshot(Scope{Namespace: ns, Context: client.ContextNamespace})
	for i := range 2 {
		snap = fetcher.Fetch(ctx, MakePlan(snap.PlanInput(time.Duration(i)*time.Minute, true, true, focus)), snap)
	}
	for _, e := range Endpoints() {
		if u := snap.Ledger[e]; u.Fetched && u.State != StateOK {
			t.Logf("%s %s: %v %v", scopeLabel(ns), e, u.State, u.Err)
		}
	}
	if snap.Ledger[Pods].State != StateOK {
		t.Fatalf("%s: pods did not load (%v): is make demo up?", scopeLabel(ns), snap.Ledger[Pods].Err)
	}
	return snap
}

// withLedger is s derived as if every endpoint it fetched had answered
// with state: denied lists carry their can-i probe, and next asks what
// is allowed or whether the metrics API is served.
func withLedger(s Snapshot, state State) Snapshot {
	out := s
	for _, e := range Endpoints() {
		if out.Ledger[e].Fetched {
			out.Ledger[e].State = state
			out.Ledger[e].Namespace = namespaceFor(e, s.Scope)
		}
	}
	return derive(out)
}

// allPending is st with every LoadBalancer still <pending>.
func allPending(st store) store {
	out := st
	out.lbs = slices.Clone(st.lbs)
	for i := range out.lbs {
		out.lbs[i].pending = true
	}
	return out
}

// documentedFailures maps the paths of s's commands that kubectl refuses
// in this cluster state to the stderr that says so: panel 7's top pods
// in a scope where pods run but none reports metrics.
func documentedFailures(s Snapshot) map[string]string {
	if s.TopPods.Avail.State != StateOK || s.TopPods.Reporting > 0 || s.Pods.Total == 0 {
		return nil
	}
	return map[string]string{
		".TopPods.CmdCPU":    kubectltest.FailNoPodMetrics,
		".TopPods.CmdMemory": kubectltest.FailNoPodMetrics,
	}
}

// collector adds the gate's commands, each held to the data layer's own
// rules first (checkDashCmd).
type collector struct {
	t      *testing.T
	shown  *kubectltest.Shown
	client *k8s.Client
}

// add adds cmd; one about obj is skipped should the cluster delete obj
// while the gate runs.
func (c collector) add(source string, cmd Cmd, obj ObjectKey) {
	c.t.Helper()
	checkDashCmd(c.t, cmd)
	if obj.Name == "" {
		c.shown.Add(c.t, source, footerCmd(cmd))
		return
	}
	c.shown.AddObject(c.t, source, footerCmd(cmd), kubectltest.Exists(c.client.Clientset, obj.Kind, obj.Namespace, obj.Name))
}

// addSnapshot adds every non-zero Cmd reachable through s's exported
// fields, so a command a panel gains later is covered without a list to
// keep; those at a path in fails have a documented failure.
func (c collector) addSnapshot(label string, s Snapshot, fails map[string]string) {
	c.t.Helper()
	walkCmds(reflect.ValueOf(s), "", ObjectKey{}, func(path string, cmd Cmd, obj ObjectKey) {
		if want, ok := fails[path]; ok {
			checkDashCmd(c.t, cmd)
			c.shown.AddFailing(c.t, label+": "+path, footerCmd(cmd), want)
			return
		}
		c.add(label+": "+path, cmd, obj)
	})
}

func (c collector) addSuggestions(label string, sgs []Suggestion) {
	c.t.Helper()
	for i, sg := range sgs {
		c.add(fmt.Sprintf("%s: next[%d] %q", label, i, sg.Question), sg.Cmd, sg.Target)
	}
}

// addProbes adds the logs command next suggests after a probe warning,
// for every container of every running pod in ns; all namespaces is
// covered by the namespaced scopes.
func (c collector) addProbes(label, ns string) {
	c.t.Helper()
	if ns == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pods, err := c.client.ListPods(ctx, ns)
	if err != nil {
		c.t.Fatalf("list pods in %s: %v", ns, err)
	}
	for _, p := range pods {
		if p.Status != "Running" {
			continue
		}
		cs, err := c.client.PodContainers(ctx, ns, p.Name)
		if err != nil {
			c.t.Fatalf("containers of %s/%s: %v", ns, p.Name, err)
		}
		for _, name := range cs.Names() {
			ev := EventRow{Object: ObjectKey{Kind: "pod", Namespace: ns, Name: p.Name}, Container: name, Reason: "Unhealthy", Counted: true}
			sg, ok := probeSuggestion(ev)
			if !ok {
				c.t.Fatalf("no probe suggestion for %s/%s -c %s", ns, p.Name, name)
			}
			c.addSuggestions(label+" (probe warning)", []Suggestion{sg})
		}
	}
}

// addDaily adds every curated command of the day the cluster can run; the
// rest are listed as not run, since k4s never offers them here.
func (c collector) addDaily(env Env) {
	c.t.Helper()
	needs := map[Needs]string{NeedsMetrics: "metrics-server", NeedsK3s: "k3s", NeedsEtcd: "k3s with embedded etcd"}
	for _, d := range DailyCommands() {
		if d.fits(env) {
			c.add("command of the day", d.Cmd, ObjectKey{})
			continue
		}
		checkDashCmd(c.t, d.Cmd)
		c.shown.AddSkip(c.t, "command of the day", footerCmd(d.Cmd), "needs "+needs[d.Needs]+", which this cluster lacks, so k4s never offers it")
	}
}

var (
	cmdType = reflect.TypeFor[Cmd]()
	keyType = reflect.TypeFor[ObjectKey]()
)

// walkCmds calls visit for every non-zero Cmd reachable through v's
// exported fields, with the object of the row that holds it when that
// row names one in a Key or Object field.
func walkCmds(v reflect.Value, path string, obj ObjectKey, visit func(string, Cmd, ObjectKey)) {
	switch {
	case v.Type() == cmdType:
		if c := v.Interface().(Cmd); !c.IsZero() {
			visit(path, c, obj)
		}
	case v.Kind() == reflect.Struct:
		own := objectOf(v)
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() {
				walkCmds(v.Field(i), path+"."+f.Name, own, visit)
			}
		}
	case v.Kind() == reflect.Slice || v.Kind() == reflect.Array:
		for i := range v.Len() {
			walkCmds(v.Index(i), fmt.Sprintf("%s[%d]", path, i), obj, visit)
		}
	}
}

// objectOf is the object a row struct names, zero for none.
func objectOf(v reflect.Value) ObjectKey {
	for _, name := range []string{"Key", "Object"} {
		if f := v.FieldByName(name); f.IsValid() && f.Type() == keyType {
			return f.Interface().(ObjectKey)
		}
	}
	return ObjectKey{}
}

// checkDashCmd holds c to the data layer's own rules: its verb is on the
// dashboard's allow-list and its String splits back into its Argv.
func checkDashCmd(t *testing.T, c Cmd) {
	t.Helper()
	if !ReadOnly(c) {
		t.Errorf("%s: not on the dashboard's verb allow-list", c.String())
	}
	words, err := kubectltest.Split(c.String())
	if err != nil || !slices.Equal(words, c.Argv()) {
		t.Errorf("%s splits into %q (%v), runs %q", c.String(), words, err, c.Argv())
	}
}

// footerCmd is c as a kubectl.Cmd, the type the footer draws.
func footerCmd(c Cmd) kcmd.Cmd {
	out := kcmd.New(c.Args...)
	out.Approx = c.Approx
	return out
}

func scopeLabel(ns string) string {
	if ns == "" {
		return "-A"
	}
	return "-n " + ns
}
