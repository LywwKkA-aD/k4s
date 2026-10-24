package k8s_test

import (
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
)

// TestExecRefusal: kubectl exec cannot open a shell in a pod that has
// ended, nor in a container that does not run; the reason says which,
// with the state kubectl get pods would show. Anything else is left to
// kubectl.
func TestExecRefusal(t *testing.T) {
	t.Parallel()

	app := func(c k8s.ContainerState) []k8s.ContainerState {
		c.Name = "app"
		return []k8s.ContainerState{c, {Name: "proxy", Running: true}}
	}
	cases := []struct {
		name      string
		state     k8s.PodState
		container string
		want      string
	}{
		{name: "running", state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{Running: true})}},
		{name: "running by default", state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{Running: true})}, container: ""},
		{
			name:  "completed",
			state: k8s.PodState{Phase: "Succeeded", Containers: app(k8s.ContainerState{Exit: &k8s.ContainerExit{Reason: "Completed"}})},
			want:  "the pod has ended (Succeeded), no container runs",
		},
		{
			name:  "failed",
			state: k8s.PodState{Phase: "Failed", Containers: app(k8s.ContainerState{Exit: &k8s.ContainerExit{Reason: "Error", Code: 1}})},
			want:  "the pod has ended (Failed), no container runs",
		},
		{
			name:  "crash looping",
			state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{Waiting: "CrashLoopBackOff", Restarts: 4})},
			want:  "container app is not running (waiting: CrashLoopBackOff)",
		},
		{
			name:  "behind an init container",
			state: k8s.PodState{Phase: "Pending", Containers: app(k8s.ContainerState{Waiting: "PodInitializing"})},
			want:  "container app is not running (waiting: PodInitializing)",
		},
		{
			name:  "exited and waiting for its restart",
			state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{Exit: &k8s.ContainerExit{Reason: "Error", Code: 2}})},
			want:  "container app is not running (exited: Error, exit 2)",
		},
		{
			name:  "exited without a reason",
			state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{Exit: &k8s.ContainerExit{Code: 137}})},
			want:  "container app is not running (exited: exit 137)",
		},
		{
			name:  "no status yet",
			state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{})},
			want:  "container app is not running",
		},
		{
			name:  "another container runs",
			state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{Waiting: "CrashLoopBackOff"})}, container: "proxy",
		},
		{
			name:  "a container the state does not list",
			state: k8s.PodState{Phase: "Running", Containers: app(k8s.ContainerState{Running: true})}, container: "db",
		},
		{name: "phase unknown", state: k8s.PodState{Phase: "Unknown"}},
		{
			name:  "a name made inert",
			state: k8s.PodState{Phase: "Running", Containers: []k8s.ContainerState{{Name: "app\x1b]0;x\x07", Waiting: "ContainerCreating"}}},
			want:  "container app is not running (waiting: ContainerCreating)",
		},
		{
			// PodStateOf makes reasons inert; a state built by hand is too.
			name: "reasons made inert",
			state: k8s.PodState{Phase: "Running", Containers: []k8s.ContainerState{
				{Name: "app", Waiting: "Crash\x1b[2J"}, {Name: "db", Exit: &k8s.ContainerExit{Reason: "Err\x1b]52;c;x\x07or", Code: 1}},
			}},
			want: "container app is not running (waiting: Crash)",
		},
		{
			name: "an exit reason made inert",
			state: k8s.PodState{Phase: "Running", Containers: []k8s.ContainerState{
				{Name: "db", Exit: &k8s.ContainerExit{Reason: "Err\x1b]52;c;x\x07or", Code: 1}},
			}},
			want: "container db is not running (exited: Error, exit 1)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.state.ExecRefusal(tc.container); got != tc.want {
				t.Errorf("ExecRefusal(%q) = %q, want %q", tc.container, got, tc.want)
			}
		})
	}
}
