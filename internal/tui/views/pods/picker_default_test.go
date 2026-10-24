package pods_test

import (
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// initCrashLoop is the demo's init-crashloop: check-config ran, migrate
// keeps failing, and app waits behind them.
func initCrashLoop() *corev1.Pod {
	p := stateOf(tuitest.Pod(demo, "init-crashloop", nil, "app"), map[string]corev1.ContainerState{"app": waiting("PodInitializing")})
	p.Status.Phase = corev1.PodPending
	p.Spec.InitContainers = []corev1.Container{{Name: "check-config"}, {Name: "migrate"}}
	p.Status.InitContainerStatuses = []corev1.ContainerStatus{
		{Name: "check-config", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed"}}},
		{Name: "migrate", RestartCount: 5, State: waiting("CrashLoopBackOff")},
	}
	return p
}

// TestPickerStartsOnTheContainerToRead: l opens the picker on the
// container the dashboard's l would read, the failing init container of
// a pod stuck in Init, else the first app container; e opens it on the
// first container that runs.
func TestPickerStartsOnTheContainerToRead(t *testing.T) {
	t.Parallel()

	half := stateOf(tuitest.Pod(demo, "pair-2", nil, "app", "proxy"), map[string]corev1.ContainerState{"app": waiting("CrashLoopBackOff")})
	cases := []struct {
		name string
		pod  *corev1.Pod
		key  string
		want views.ContainerPromptRequestMsg
	}{
		{
			name: "logs of a pod stuck in Init", pod: initCrashLoop(), key: "l",
			want: views.ContainerPromptRequestMsg{
				Namespace: demo, Pods: []string{"init-crashloop"}, NextKind: "logs", Target: podRef(demo, "init-crashloop"),
				Containers: []string{"app", "check-config", "migrate"}, Init: []string{"check-config", "migrate"}, Default: "migrate",
			},
		},
		{
			name: "logs of a healthy pod", pod: tuitest.Pod(demo, "pair-1", nil, "app", "proxy"), key: "l",
			want: views.ContainerPromptRequestMsg{
				Namespace: demo, Pods: []string{"pair-1"}, NextKind: "logs", Target: podRef(demo, "pair-1"),
				Containers: []string{"app", "proxy"}, Default: "app",
			},
		},
		{
			name: "logs of a crashing app container", pod: half, key: "l",
			want: views.ContainerPromptRequestMsg{
				Namespace: demo, Pods: []string{"pair-2"}, NextKind: "logs", Target: podRef(demo, "pair-2"),
				Containers: []string{"app", "proxy"}, Default: "app",
			},
		},
		{
			name: "exec beside a crashing container", pod: half, key: "e",
			want: views.ContainerPromptRequestMsg{
				Namespace: demo, Pods: []string{"pair-2"}, NextKind: "exec", Target: podRef(demo, "pair-2"),
				Containers: []string{"app", "proxy"}, Shell: views.ExecShell, Default: "proxy",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := tuitest.NewFakeClient(t, tuitest.WithObjects(tuitest.Namespace(demo), tc.pod))
			_, out := tuitest.Drive(t, mounted(t, c, demo), tuitest.Press(tc.key))
			if reqs := tuitest.Requests(out); len(reqs) != 1 || !tuitest.Contains(reqs, tc.want) {
				t.Fatalf("want only %+v, got:\n%s", tc.want, tuitest.Describe(reqs))
			}
		})
	}
}
