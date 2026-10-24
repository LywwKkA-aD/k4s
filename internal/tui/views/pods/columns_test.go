package pods_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// restarted is a pod whose only container restarted 3 times, last 3h ago.
// Hours keep "(3h ago)" stable however slow the test run.
func restarted(ns, name string) *corev1.Pod {
	p := tuitest.Pod(ns, name, nil, tuitest.ContainerApp)
	cs := &p.Status.ContainerStatuses[0]
	cs.RestartCount = 3
	cs.LastTerminationState.Terminated = &corev1.ContainerStateTerminated{
		FinishedAt: metav1.NewTime(time.Now().Add(-3 * time.Hour)),
	}
	return p
}

// initCrashLooping is a pod whose init container is in CrashLoopBackOff
// after n restarts, the last a few minutes ago: kubectl prints it as
// Init:CrashLoopBackOff with "n (4m30s ago)".
func initCrashLooping(ns, name string, n int32) *corev1.Pod {
	p := tuitest.Pod(ns, name, nil, tuitest.ContainerApp)
	p.Spec.InitContainers = []corev1.Container{{Name: "init", Image: "busybox"}}
	p.Status.Phase = corev1.PodPending
	p.Status.InitContainerStatuses = []corev1.ContainerStatus{{
		Name:         "init",
		RestartCount: n,
		State:        corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
		LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			FinishedAt: metav1.NewTime(time.Now().Add(-4*time.Minute - 30*time.Second)),
		}},
	}}
	p.Status.ContainerStatuses[0].Ready = false
	p.Status.ContainerStatuses[0].State = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "PodInitializing"}}
	return p
}

// rowOf is the screen line that shows name.
func rowOf(screen, name string) string {
	for _, l := range strings.Split(screen, "\n") {
		if strings.Contains(l, name) {
			return l
		}
	}
	return ""
}

func TestColumnsShowWhatKubectlPrints(t *testing.T) {
	t.Parallel()

	objs := []runtime.Object{tuitest.Namespace(demo), restarted(demo, "api-0")}
	m := mounted(t, tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), demo)
	row := rowOf(tuitest.Screen(m), "api-0")
	for _, want := range []string{"1/1", "Running", "3 (3h ago)", "90m"} {
		if !strings.Contains(row, want) {
			t.Errorf("row %q lacks %q", row, want)
		}
	}
}

// TestStatusAndRestartsBeforeName: STATUS and RESTARTS show all kubectl
// prints for them, and NAME is no wider than its longest name, at the
// default size and wider.
func TestStatusAndRestartsBeforeName(t *testing.T) {
	t.Parallel()

	objs := []runtime.Object{
		tuitest.Namespace(demo),
		initCrashLooping(demo, "init-crashloop", 127),
		tuitest.Pod(demo, "crash-loop", nil, tuitest.ContainerApp),
	}
	for _, width := range []int{120, 207} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			t.Parallel()
			m := newView(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), demo)
			m, _ = tuitest.Mount(t, m, width, 20)
			screen := tuitest.Screen(m)
			row := rowOf(screen, "init-crashloop")
			if !strings.Contains(row, "Init:CrashLoopBackOff") || !strings.Contains(row, "127 (4m") || !strings.Contains(row, "s ago)") {
				t.Errorf("STATUS or RESTARTS is cut: %q", row)
			}
			header := rowOf(screen, "READY")
			if got, want := strings.Index(header, "READY")-strings.Index(header, "NAME"), len("init-crashloop")+2; got != want {
				t.Errorf("NAME takes %d columns, want %d for its longest name:\n%s", got, want, screen)
			}
		})
	}
}

// TestPodNamesKeepTheirSuffix: when NAME is cut, the pods of one
// ReplicaSet still read apart, and the row still acts on the raw pod.
func TestPodNamesKeepTheirSuffix(t *testing.T) {
	t.Parallel()

	objs := make([]runtime.Object, 0, 6)
	objs = append(objs, tuitest.Namespace(demo), tuitest.Namespace("kube-system"))
	for _, name := range []string{"nginx-59f9f966f-b6bs7", "nginx-59f9f966f-klrxn", "nginx-59f9f966f-pmxft"} {
		objs = append(objs, restarted(demo, name))
	}
	long := "local-path-provisioner-77b9867795-bqjrc"
	objs = append(objs, initCrashLooping("kube-system", long, 241))
	m := newView(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), "")
	m, _ = tuitest.Mount(t, m, 80, 20)
	screen := tuitest.Screen(m)
	for _, suffix := range []string{"-b6bs7", "-klrxn", "-pmxft", "-bqjrc"} {
		if !strings.Contains(screen, suffix) {
			t.Errorf("no pod ends in %s:\n%s", suffix, screen)
		}
	}
	if strings.Contains(screen, long) {
		t.Fatalf("the long name is not cut at 80 columns:\n%s", screen)
	}
	_, msgs := tuitest.Drive(t, m, keys(down(3), tuitest.Enter())...)
	want := views.DescribeRequestMsg{Kind: "pod", Namespace: "kube-system", Name: long}
	if !tuitest.Contains(msgs, want) {
		t.Errorf("Enter on the cut row asked for %v, want %v", tuitest.Requests(msgs), want)
	}
}

// TestTableFitsTheWidth: no line of the table is wider than the screen, in
// one namespace and in all of them.
func TestTableFitsTheWidth(t *testing.T) {
	t.Parallel()

	long := "payments-worker-7d9c8b6f5-abcde"
	objs := []runtime.Object{
		tuitest.Namespace("cert-manager"),
		restarted("cert-manager", long),
		tuitest.Pod("cert-manager", "short", nil, tuitest.ContainerApp),
	}
	cases := []struct {
		namespace string
		width     int
	}{
		{namespace: "", width: 60},
		{namespace: "", width: 80},
		{namespace: "cert-manager", width: 80},
		{namespace: "", width: 120},
		{namespace: "cert-manager", width: 200},
	}
	for _, tc := range cases {
		t.Run(tc.namespace+"@"+strconv.Itoa(tc.width), func(t *testing.T) {
			t.Parallel()
			m := newView(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), tc.namespace)
			m, _ = tuitest.Mount(t, m, tc.width, 20)
			screen := tuitest.Screen(m)
			for _, l := range strings.Split(screen, "\n") {
				if w := ansi.StringWidth(l); w > tc.width {
					t.Errorf("line is %d wide, over %d: %q", w, tc.width, l)
				}
			}
			if tc.width >= 80 && !strings.Contains(screen, "3 (3h ago)") {
				t.Errorf("RESTARTS is cut:\n%s", screen)
			}
			if tc.width >= 120 && !strings.Contains(screen, long) {
				t.Errorf("NAME does not widen with the screen:\n%s", screen)
			}
		})
	}
}
