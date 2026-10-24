package dashboard_test

import (
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// scoped is base listing namespace ns, as after :ns or :pods <ns> and q.
func scoped(base func() dash.Snapshot, ns string) func() dash.Snapshot {
	return func() dash.Snapshot {
		s := base()
		s.Scope = dash.Scope{Namespace: ns}
		s.Pods.Scope = ns
		s.Nodes.PodsNamespace = ns
		return s
	}
}

// bareNamespace is a namespace with bare pods and no workloads.
func bareNamespace() dash.Snapshot {
	s := scoped(allClear, "k4s-broken")()
	s.Workloads = dash.WorkloadsPanel{
		Cmd:    kc("get", "deploy,sts,ds", "-n", "k4s-broken"),
		Deploy: dash.KindSummary{Avail: ok()}, STS: dash.KindSummary{Avail: ok()}, DS: dash.KindSummary{Avail: ok()},
		Jobs: dash.JobsSummary{Avail: ok()}, Cron: dash.CronSummary{Avail: ok()},
	}
	return s
}

// TestAScopedDashboardSaysSo: a dashboard listing one namespace says so in
// its verdict, all clear or not, and labels what it counts only there.
func TestAScopedDashboardSaysSo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		base      func() dash.Snapshot
		w, h      int
		want, not []string
	}{
		{
			name: "all clear", base: scoped(allClear, "k4s-demo"), w: wideW, h: wideH,
			want: []string{"● all clear in ns k4s-demo · watched since 14:02", "PODS IN NS"},
			not:  []string{"112/250", "41/110"},
		},
		{
			name: "attention", base: scoped(busyK3s, "shop"), w: wideW, h: wideH,
			want: []string{"◆ ns shop  ▲ attention  ▲ 3 CrashLoopBackOff", "61/65 ready · ns shop", "type=Warning · 1h · ns shop"},
		},
		{
			name: "attention, compact", base: scoped(busyK3s, "shop"), w: 80, h: 24,
			want: []string{"◆ ns shop  ▲ 3 CrashLoop"},
		},
		{
			name: "every namespace", base: allClear, w: wideW, h: wideH,
			want: []string{"● all clear · watched since 14:02", "112/250"},
			not:  []string{"◆ ns", "PODS IN NS", "· ns "},
		},
		{
			name: "no workloads in the namespace", base: bareNamespace, w: wideW, h: wideH,
			want: []string{"○ no deployments, statefulsets or daemonsets in k4s-broken"},
			not:  []string{"all 0 ready", "0/0 ready"},
		},
		{
			name: "no workloads, folded", base: bareNamespace, w: 100, h: 18,
			want: []string{"4 workloads  ○ none in k4s-broken"},
			not:  []string{"0/0 ready"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			screen := tuitest.Screen(mount(t, newFeed(tt.base), tt.w, tt.h))
			requireSize(t, screen, tt.w, tt.h)
			requireAll(t, screen, tt.want, tt.not)
		})
	}
}
