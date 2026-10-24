package dashboard_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// manyRestarts is the busy fixture with 20 pods restarted in the last day,
// 14 of them kept as rows, as past the data layer's cap.
func manyRestarts() dash.Snapshot {
	s := busyK3s()
	rows := make([]dash.PodRow, 0, 14)
	for i := range 14 {
		rows = append(rows, problem("growlytics", fmt.Sprintf("worker-%02d", i), "Running", 1, 1, 2,
			time.Duration(i+1)*time.Hour, 2*day, "k3s-agent-1", dash.SevInfo))
	}
	s.Pods.Restarted, s.Pods.RestartedCount = rows, 20
	return s
}

// TestEveryRestartIsCountedAndZoomShowsThem: the pods footer counts every
// pod restarted in the last day; the panel lists three of them, and
// zoomed as many as fit.
func TestEveryRestartIsCountedAndZoomShowsThem(t *testing.T) {
	t.Parallel()

	m := mount(t, newFeed(manyRestarts), wideW, wideH)
	requireAll(t, tuitest.Screen(m), []string{"20 restarting", "worker-02"}, []string{"worker-03", "3 restarting"})
	m, _ = press(t, m, "3", "z")
	requireAll(t, tuitest.Screen(m), []string{"worker-03", "worker-13", "20 restarting"}, nil)
	m, _ = press(t, m, "end")
	if got := command(m); got == "" {
		t.Fatal("no command on the last zoomed row")
	}
}
