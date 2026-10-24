package dash

import "testing"

// TestSummariesAreMarkedApprox: a row whose command lists more, or other,
// than the row shows carries ≈: the jobs line counts failures in the last
// hour of a list without that window, the ServiceLB line counts svclb
// daemonsets from the LoadBalancer services, and panel 5 shows only the
// last hour of the warnings kubectl events lists.
func TestSummariesAreMarkedApprox(t *testing.T) {
	t.Parallel()

	s := tickAt(t, newAPIServer(t, busyK3s(fixedNow)), NewSnapshot(Scope{}), 0)
	tests := []struct {
		name string
		cmd  Cmd
	}{
		{name: "jobs", cmd: s.Workloads.Jobs.Cmd},
		{name: "servicelb", cmd: s.K3s.ServiceLB.Cmd},
		{name: "events", cmd: s.Events.Cmd},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.cmd.IsZero() || !tt.cmd.Approx {
				t.Fatalf("%s command %q is not marked ≈", tt.name, tt.cmd)
			}
		})
	}
	if s.Workloads.Cron.Cmd.Approx {
		t.Fatal("the cron line lists what kubectl get cronjobs lists: no ≈")
	}
}
