package dashboard_test

import (
	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
)

// pluginText is how the lists word an exec credential plugin that failed
// without a terminal (k8s.Classify).
const pluginText = "credentials: plugin exec-plugin.sh failed (exit 1) · log in with kubectl in a terminal, then press r"

// loggedOut is a cluster k4s could never reach for want of credentials:
// every source failed before it answered.
func loggedOut() dash.Snapshot {
	var s dash.Snapshot
	s.At = start
	s.Auth = 1
	no := dash.Avail{State: dash.StateUnauthorized}
	for _, e := range dash.Endpoints() {
		s.Ledger[e] = dash.Usage{Fetched: true, State: dash.StateUnauthorized}
	}
	s.Cluster = dash.ClusterPanel{
		Cmd: kc("get", "--raw=/readyz?verbose"), API: dash.APIRow{Avail: no}, Version: dash.VersionRow{Avail: no},
		You: dash.TextRow{Avail: no}, Age: dash.AgeRow{Avail: no}, Namespaces: dash.NamespacesRow{Avail: no},
		Storage: dash.StorageRow{Avail: no}, Network: dash.NetworkRow{Avail: no},
	}
	s.Nodes = dash.NodesPanel{Avail: no, Metrics: no, Cmd: kc("get", "nodes", "-o", "wide")}
	s.Pods = dash.PodsPanel{Avail: no, Cmd: kc("get", "pods", "-A")}
	s.Workloads = dash.WorkloadsPanel{
		Cmd: kc("get", "deploy,sts,ds", "-A"), Deploy: dash.KindSummary{Avail: no}, STS: dash.KindSummary{Avail: no},
		DS: dash.KindSummary{Avail: no}, Jobs: dash.JobsSummary{Avail: no}, Cron: dash.CronSummary{Avail: no},
	}
	s.Events = dash.EventsPanel{Avail: no, Cmd: kc("events", "-A", "--types=Warning")}
	s.K3s = dash.K3sPanel{Hidden: "not k3s"}
	s.Verdict = dash.Verdict{Partial: true, Cmd: approxCmd("get", "nodes,pods,deploy,sts,ds", "-A"), Auth: pluginText}
	s.Next = []dash.Suggestion{{
		Cmd: kc("auth", "whoami"), Question: "does kubectl log you in?", Action: dash.ActionCopy,
		Target: dash.ObjectKey{Kind: "login"}, Sev: dash.SevFailing,
	}}
	s.Daily = daily()
	return s
}
