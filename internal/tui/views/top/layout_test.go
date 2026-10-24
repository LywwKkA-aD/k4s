package top_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LywwKkA-aD/k4s/internal/k8s/k8stest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
)

// bodyHeight is the body of an 80x24 terminal.
const bodyHeight = 18

// busyPods are 30 pods in two namespaces, the busiest first, names short
// and long; ids are the pod suffixes that tell them apart, in table
// order: NAME is cut in the middle and keeps them.
func busyPods() (pods []k8stest.PodMetrics, ids []string) {
	mids := []string{"web", "local-path-provisioner-77b9867795", "api", strings.Repeat("x", 60)}
	for i := range 30 {
		ns := "demo"
		if i%2 == 1 {
			ns = "kube-system"
		}
		pods = append(pods, k8stest.PodMetrics{
			Namespace:  ns,
			Name:       fmt.Sprintf("a%02d-%s-t%02d", i, mids[i%len(mids)], i),
			Containers: []k8stest.ContainerUsage{{Name: "app", CPU: fmt.Sprintf("%dm", 1000-i), Memory: "128Mi"}},
		})
		ids = append(ids, fmt.Sprintf("-t%02d", i))
	}
	return pods, ids
}

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every row is one
// screen line, the table fits the screen and the cursor row shows.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	pods, ids := busyPods()
	m, _ := fresh(k8stest.NewServerClient(t, k8stest.Metrics(pods, nil)), "")
	m, _ = tuitest.Mount(t, m, 120, bodyHeight)
	tuitest.CheckListLayout(t, m, bodyHeight, ids)
}

// TestNameTakesTheRoomThereIs: at 120 columns the longest pod name of a
// k3s cluster shows whole.
func TestNameTakesTheRoomThereIs(t *testing.T) {
	t.Parallel()

	long := "local-path-provisioner-77b9867795-bqjrc"
	pods := []k8stest.PodMetrics{
		{Namespace: "kube-system", Name: long, Containers: []k8stest.ContainerUsage{{Name: "app", CPU: "2m", Memory: "9Mi"}}},
		{Namespace: "kube-system", Name: "metrics-server-6dc596dfb8-p8tgk", Containers: []k8stest.ContainerUsage{{Name: "app", CPU: "5m", Memory: "38Mi"}}},
	}
	m, _ := fresh(k8stest.NewServerClient(t, k8stest.Metrics(pods, nil)), "")
	m, _ = tuitest.Mount(t, m, 120, bodyHeight)
	if screen := tuitest.Screen(m); !strings.Contains(screen, long) {
		t.Errorf("NAME is cut:\n%s", screen)
	}
}
