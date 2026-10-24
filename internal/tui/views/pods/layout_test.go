package pods_test

import (
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// bodyHeight is the body of an 80x24 terminal.
const bodyHeight = 18

// manyPods are 30 pods in two namespaces, names short and long, each
// told apart by its suffix, which a cut keeps; ids are those suffixes in
// table order.
func manyPods() (objs []runtime.Object, ids []string) {
	mids := []string{"web", "local-path-provisioner-77b9867795", strings.Repeat("x", 60), "nginx-59f9f966f"}
	objs = make([]runtime.Object, 0, 32)
	objs = append(objs, tuitest.Namespace(demo), tuitest.Namespace("kube-system"))
	for i := range 30 {
		ns := demo
		if i >= 20 {
			ns = "kube-system"
		}
		p := tuitest.Pod(ns, fmt.Sprintf("a%02d-%s-p%02d", i, mids[i%len(mids)], i), nil, tuitest.ContainerApp)
		if i%5 == 0 {
			crashLoop(p, 241)
		}
		objs = append(objs, p)
		ids = append(ids, fmt.Sprintf("-p%02d", i))
	}
	return objs, ids
}

// crashLoop makes p's only container wait in CrashLoopBackOff after n
// restarts, the last 3h ago.
func crashLoop(p *corev1.Pod, n int32) {
	restarted := restarted(p.Namespace, p.Name)
	cs := restarted.Status.ContainerStatuses[0]
	cs.RestartCount = n
	cs.Ready = false
	cs.State = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
	p.Status.ContainerStatuses = []corev1.ContainerStatus{cs}
}

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every pod row
// is one screen line, the table fits the screen and the cursor row shows.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, ns := range []string{"", demo} {
		t.Run("namespace "+ns, func(t *testing.T) {
			t.Parallel()
			objs, ids := manyPods()
			if ns != "" {
				ids = ids[:20]
			}
			m := newView(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), ns)
			m, _ = tuitest.Mount(t, m, 120, bodyHeight)
			tuitest.CheckListLayout(t, m, bodyHeight, ids)
		})
	}
}
