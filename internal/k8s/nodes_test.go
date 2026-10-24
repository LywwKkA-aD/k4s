package k8s

import (
	"context"
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// nodesNow is the clock of these tests, the one a node's age counts back
// from.
var nodesNow = podNow

// fakeNode is a node with the given labels, Ready condition (nil for
// none) and kubelet version, created 49 hours before nodesNow, on k3s
// with containerd.
func fakeNode(name string, labels map[string]string, ready *corev1.ConditionStatus, version string) *corev1.Node {
	n := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels, CreationTimestamp: metav1.NewTime(nodesNow.Add(-49 * time.Hour))},
		Status: corev1.NodeStatus{
			NodeInfo: corev1.NodeSystemInfo{
				KubeletVersion: version, OperatingSystem: "linux", Architecture: "arm64",
				OSImage: "K3s " + version, KernelVersion: "6.8.0-45-generic", ContainerRuntimeVersion: "containerd://2.3.4-k3s1",
			},
			Addresses: []corev1.NodeAddress{
				{Type: corev1.NodeHostName, Address: name},
				{Type: corev1.NodeInternalIP, Address: "192.168.1.10"},
			},
		},
	}
	if ready != nil {
		n.Status.Conditions = []corev1.NodeCondition{
			{Type: corev1.NodeMemoryPressure, Status: corev1.ConditionFalse},
			{Type: corev1.NodeReady, Status: *ready},
		}
	}
	return n
}

func condition(s corev1.ConditionStatus) *corev1.ConditionStatus { return &s }

const rolePrefix = "node-role.kubernetes.io/"

// wide is a node as fakeNode makes it, with the columns -o wide adds.
func wide(n Node) Node {
	n.InternalIP, n.ExternalIP = "192.168.1.10", "<none>"
	n.OSImage, n.KernelVersion, n.ContainerRuntime = "K3s "+n.Version, "6.8.0-45-generic (arm64)", "containerd://2.3.4-k3s1"
	return n
}

// TestListNodesAsKubectlGetNodesWide pins the columns of `kubectl get
// nodes -o wide` as a current API server prints them, on the nodes a k3s
// cluster has: servers with and without embedded etcd, agents, cordoned
// and not-ready nodes, kubelets of different versions mid-upgrade, a node
// with an external address and one that reports nothing.
func TestListNodesAsKubectlGetNodesWide(t *testing.T) {
	t.Parallel()

	ready, notReady, unknown := condition(corev1.ConditionTrue), condition(corev1.ConditionFalse), condition(corev1.ConditionUnknown)
	cordoned := fakeNode("e-cordoned", nil, ready, "v1.35.2+k3s1")
	cordoned.Spec.Unschedulable = true
	cordoned.Spec.Taints = []corev1.Taint{{Key: "node.kubernetes.io/unschedulable", Effect: corev1.TaintEffectNoSchedule}}
	bare := fakeNode("g-bare", map[string]string{rolePrefix: "", "kubernetes.io/role": ""}, nil, "v1.36.5+k3s1")
	bare.Status.Addresses = nil
	bare.Status.NodeInfo = corev1.NodeSystemInfo{KubeletVersion: "v1.36.5+k3s1"}
	public := fakeNode("h-public", nil, ready, "v1.36.5+k3s1")
	public.Status.Addresses = append(public.Status.Addresses, corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: "203.0.113.7"})
	publicWant := wide(Node{Name: "h-public", Status: "Ready", Roles: "<none>", Version: "v1.36.5+k3s1"})
	public.Status.NodeInfo.Architecture = ""
	publicWant.ExternalIP, publicWant.KernelVersion = "203.0.113.7", "6.8.0-45-generic"

	cases := []struct {
		node *corev1.Node
		want Node
	}{
		{
			node: fakeNode("a-server", map[string]string{rolePrefix + "control-plane": "true", rolePrefix + "master": "true"}, ready, "v1.36.5+k3s1"),
			want: wide(Node{Name: "a-server", Status: "Ready", Roles: "control-plane,master", Version: "v1.36.5+k3s1"}),
		},
		{
			node: fakeNode("b-etcd", map[string]string{rolePrefix + "master": "true", rolePrefix + "etcd": "true", rolePrefix + "control-plane": "true"}, ready, "v1.36.5+k3s1"),
			want: wide(Node{Name: "b-etcd", Status: "Ready", Roles: "control-plane,etcd,master", Version: "v1.36.5+k3s1"}),
		},
		{
			node: fakeNode("c-agent", map[string]string{"kubernetes.io/hostname": "c-agent"}, ready, "v1.35.2+k3s1"),
			want: wide(Node{Name: "c-agent", Status: "Ready", Roles: "<none>", Version: "v1.35.2+k3s1"}),
		},
		{
			node: fakeNode("d-worker", map[string]string{"kubernetes.io/role": "worker"}, notReady, "v1.34.1"),
			want: wide(Node{Name: "d-worker", Status: "NotReady", Roles: "worker", Version: "v1.34.1"}),
		},
		{
			node: cordoned,
			want: wide(Node{Name: "e-cordoned", Status: "Ready,SchedulingDisabled", Roles: "<none>", Version: "v1.35.2+k3s1"}),
		},
		{
			node: fakeNode("f-lost", nil, unknown, "v1.36.5+k3s1"),
			want: wide(Node{Name: "f-lost", Status: "NotReady", Roles: "<none>", Version: "v1.36.5+k3s1"}),
		},
		{
			node: bare,
			want: Node{
				Name: "g-bare", Status: "Unknown", Roles: "<none>", Version: "v1.36.5+k3s1",
				InternalIP: "<none>", ExternalIP: "<none>", OSImage: "<unknown>", KernelVersion: "<unknown>", ContainerRuntime: "<unknown>",
			},
		},
		{node: public, want: publicWant},
	}
	objs := make([]runtime.Object, 0, len(cases))
	for _, tc := range cases {
		objs = append(objs, tc.node)
	}
	c := &Client{Clientset: fake.NewSimpleClientset(objs...), Context: "test"}
	got, err := c.ListNodes(context.Background(), nodesNow)
	if err != nil {
		t.Fatalf("ListNodes: %v", err)
	}
	if len(got) != len(cases) {
		t.Fatalf("got %d nodes, want %d", len(got), len(cases))
	}
	for i, tc := range cases {
		want := tc.want
		want.Age = 49 * time.Hour
		if got[i] != want {
			t.Errorf("node %d =\n%+v\nwant\n%+v", i, got[i], want)
		}
	}
}

func TestListNodesPassesTheListOptionsAndWrapsErrors(t *testing.T) {
	t.Parallel()

	cs := fake.NewSimpleClientset()
	var rv string
	cs.PrependReactor("list", "nodes", func(a ktesting.Action) (bool, runtime.Object, error) {
		if la, ok := a.(interface{ GetListOptions() metav1.ListOptions }); ok {
			rv = la.GetListOptions().ResourceVersion
		}
		return true, nil, errors.New("boom")
	})
	c := &Client{Clientset: cs, Context: "test"}
	_, err := c.ListNodes(context.Background(), nodesNow, FromCache())
	if err == nil || err.Error() != "list nodes: boom" {
		t.Errorf("err = %v, want list nodes: boom", err)
	}
	if rv != "0" {
		t.Errorf("ResourceVersion = %q, want 0", rv)
	}
}
