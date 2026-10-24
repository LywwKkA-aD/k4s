package dash_test

import (
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
)

// TestLogsContainer: the container other views open logs on is the one
// the dashboard's logs suggestions name.
func TestLogsContainer(t *testing.T) {
	t.Parallel()

	running := corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}
	crashing := corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
	pod := func(app corev1.ContainerState, migrate *corev1.ContainerState) *corev1.Pod {
		p := &corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}, {Name: "proxy"}}}}
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "app", State: app}, {Name: "proxy", State: running}}
		if migrate != nil {
			p.Spec.InitContainers = []corev1.Container{{Name: "migrate"}}
			p.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "migrate", State: *migrate, RestartCount: 4}}
		}
		return p
	}
	cases := []struct {
		name string
		pod  *corev1.Pod
		want string
		init bool
	}{
		{name: "an init container keeps the pod from starting", pod: pod(corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "PodInitializing"}}, &crashing), want: "migrate", init: true},
		{name: "an app container crashes", pod: pod(crashing, nil), want: "app"},
		{name: "a healthy pod", pod: pod(running, nil), want: "app"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if name, init := dash.LogsContainer(tc.pod); name != tc.want || init != tc.init {
				t.Errorf("LogsContainer = %q init=%v, want %q init=%v", name, init, tc.want, tc.init)
			}
		})
	}
}
