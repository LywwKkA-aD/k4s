package nodes_test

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

// manyNodes are 30 nodes with short names and long cloud ones, managed
// kubelet versions and long kernels; ids are the name prefixes that tell
// them apart, in table order.
func manyNodes() (objs []runtime.Object, ids []string) {
	tails := []string{"agent", "ip-10-0-1-23.eu-west-1.compute.internal", "server", "worker"}
	for i := range 30 {
		n := node(fmt.Sprintf("n%02d-%s", i, tails[i%len(tails)]), fmt.Sprintf("10.0.%d.%d", i, 100+i), "v1.30.4-eks-a737599", "arm64",
			map[string]string{rolePrefix + "control-plane": "true", rolePrefix + "etcd": "true", rolePrefix + "master": "true"}, i%3)
		n.Status.NodeInfo.KernelVersion = "7.2.12-orbstack-00394-gbecdd6130068"
		n.Status.NodeInfo.OSImage = "Amazon Linux 2023.5.20240805"
		if i%4 == 0 {
			n.Spec.Unschedulable = true
			n.Status.Conditions[0].Status = corev1.ConditionFalse
			n.Status.Addresses = append(n.Status.Addresses, corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: "203.0.113." + fmt.Sprint(i)})
		}
		objs = append(objs, n)
		ids = append(ids, fmt.Sprintf("n%02d", i))
	}
	return objs, ids
}

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every node is
// one screen line, the table fits the screen and the cursor row shows.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	objs, ids := manyNodes()
	m, _ := clocked(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)))
	m, _ = tuitest.Mount(t, m, 120, bodyHeight)
	tuitest.CheckListLayout(t, m, bodyHeight, ids)
}

// TestColumnsAreWideOnesFromTheLeft: on a one-node k3s the columns are those
// of `kubectl get nodes -o wide`, the first ones on a narrow screen and all
// of them on a wide one.
func TestColumnsAreWideOnesFromTheLeft(t *testing.T) {
	t.Parallel()

	wide := []string{"NAME", "STATUS", "ROLES", "AGE", "VERSION", "INTERNAL-IP", "EXTERNAL-IP", "OS-IMAGE", "KERNEL-VERSION", "CONTAINER-RUNTIME"}
	cases := []struct {
		width int
		want  int
	}{
		{width: 40, want: 3},
		{width: 60, want: 5},
		{width: 120, want: 9},
		{width: 207, want: 10},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.width), func(t *testing.T) {
			t.Parallel()
			server := node("k4s-server", "192.168.156.2", "v1.36.5+k3s1", "arm64", map[string]string{rolePrefix + "control-plane": "true"}, 0)
			server.Status.NodeInfo.KernelVersion = "7.2.12-orbstack-00394-gbecdd6130068"
			m, _ := clocked(tuitest.NewFakeClient(t, tuitest.WithObjects(server)))
			m, _ = tuitest.Mount(t, m, tc.width, bodyHeight)
			header := strings.Fields(screenLines(m)[0])
			if len(header) != tc.want || strings.Join(header, " ") != strings.Join(wide[:tc.want], " ") {
				t.Errorf("header = %q, want the first %d of %q", header, tc.want, wide)
			}
		})
	}
}
