package pods_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	corev1 "k8s.io/api/core/v1"

	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// stateOf sets the state of each container of p, by name.
func stateOf(p *corev1.Pod, states map[string]corev1.ContainerState) *corev1.Pod {
	out := p.DeepCopy()
	for i, cs := range out.Status.ContainerStatuses {
		if st, ok := states[cs.Name]; ok {
			out.Status.ContainerStatuses[i].State = st
		}
	}
	return out
}

func waiting(reason string) corev1.ContainerState {
	return corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason}}
}

// TestExecRefusesWhatCannotRunAShell: e says why up front, from the
// lookup it already makes, for a pod that has ended or a container that
// does not run, instead of handing the terminal to a kubectl exec that
// can only fail. A pod with one container still running opens the picker.
func TestExecRefusesWhatCannotRunAShell(t *testing.T) {
	t.Parallel()

	done := stateOf(tuitest.Pod(demo, "heartbeat-1", nil, "heartbeat"), map[string]corev1.ContainerState{
		"heartbeat": {Terminated: &corev1.ContainerStateTerminated{Reason: "Completed"}},
	})
	done.Status.Phase = corev1.PodSucceeded
	failed := done.DeepCopy()
	failed.Name, failed.Status.Phase = "heartbeat-2", corev1.PodFailed
	crash := stateOf(tuitest.Pod(demo, "crash-1", nil, "app"), map[string]corev1.ContainerState{"app": waiting("CrashLoopBackOff")})
	neither := stateOf(tuitest.Pod(demo, "pair-1", nil, "app", "proxy"), map[string]corev1.ContainerState{
		"app": waiting("ContainerCreating"), "proxy": waiting("ContainerCreating"),
	})
	half := stateOf(tuitest.Pod(demo, "pair-2", nil, "app", "proxy"), map[string]corev1.ContainerState{"app": waiting("CrashLoopBackOff")})
	cases := []struct {
		name string
		pod  *corev1.Pod
		want tea.Msg
	}{
		{
			name: "a completed pod", pod: done,
			want: views.StatusMsg{Level: status.Warn, Text: "exec: demo/heartbeat-1: the pod has ended (Succeeded), no container runs"},
		},
		{
			name: "a failed pod", pod: failed,
			want: views.StatusMsg{Level: status.Warn, Text: "exec: demo/heartbeat-2: the pod has ended (Failed), no container runs"},
		},
		{
			name: "a crash-looping container", pod: crash,
			want: views.StatusMsg{Level: status.Warn, Text: "exec: demo/crash-1: container app is not running (waiting: CrashLoopBackOff)"},
		},
		{
			name: "no container running yet", pod: neither,
			want: views.StatusMsg{Level: status.Warn, Text: "exec: demo/pair-1: container app is not running (waiting: ContainerCreating)"},
		},
		{
			name: "one container of two running", pod: half,
			want: views.ContainerPromptRequestMsg{
				Namespace: demo, Pods: []string{"pair-2"}, Containers: []string{"app", "proxy"}, NextKind: "exec",
				Target: podRef(demo, "pair-2"), Shell: views.ExecShell, Default: "proxy",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := tuitest.NewFakeClient(t, tuitest.WithObjects(tuitest.Namespace(demo), tc.pod))
			_, out := tuitest.Drive(t, mounted(t, c, demo), tuitest.Press("e"))
			if reqs := tuitest.Requests(out); len(reqs) != 1 || !tuitest.Contains(reqs, tc.want) {
				t.Fatalf("want only %+v, got:\n%s", tc.want, tuitest.Describe(reqs))
			}
		})
	}
}
