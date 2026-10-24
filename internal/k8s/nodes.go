package k8s

import (
	"context"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
)

const (
	// nodeRolePrefix labels a node with a role: node-role.kubernetes.io/<role>.
	nodeRolePrefix = "node-role.kubernetes.io/"
	// nodeRoleLabel is the older label that names one role as its value.
	nodeRoleLabel = "kubernetes.io/role"
)

// Node is a node as `kubectl get nodes -o wide` lists it.
type Node struct {
	Name string
	// Status is kubectl's STATUS: Ready, NotReady or Unknown, with
	// SchedulingDisabled after a comma on a cordoned node.
	Status string
	// Roles are the node's roles, sorted and comma-joined as kubectl
	// joins them: k3s servers show control-plane,master, or
	// control-plane,etcd,master with embedded etcd. "<none>" for an agent.
	Roles      string
	Age        time.Duration
	Version    string
	InternalIP string // "<none>" when the node reports none
	ExternalIP string // "<none>" when the node reports none
	// OSImage, KernelVersion and ContainerRuntime are what the kubelet
	// reports, "<unknown>" when it reports nothing. A current API server
	// prints the architecture after the kernel, "6.8.0-45-generic (arm64)".
	OSImage          string
	KernelVersion    string
	ContainerRuntime string
}

// ListNodes lists the cluster's nodes with their age at now, a consistent
// read unless opts say otherwise.
func (c *Client) ListNodes(ctx context.Context, now time.Time, opts ...ListOption) ([]Node, error) {
	list, err := c.Clientset.CoreV1().Nodes().List(ctx, listOptions(opts))
	if err != nil {
		return nil, &CallError{Verb: "list", Resource: "nodes", ClusterScoped: true, Err: err}
	}
	out := make([]Node, 0, len(list.Items))
	for i := range list.Items {
		n := &list.Items[i]
		out = append(out, Node{
			Name:             n.Name,
			Status:           nodeStatus(n),
			Roles:            nodeRoles(n),
			Age:              now.Sub(n.CreationTimestamp.Time),
			Version:          n.Status.NodeInfo.KubeletVersion,
			InternalIP:       nodeAddress(n, corev1.NodeInternalIP),
			ExternalIP:       nodeAddress(n, corev1.NodeExternalIP),
			OSImage:          orUnknown(n.Status.NodeInfo.OSImage),
			KernelVersion:    nodeKernel(n),
			ContainerRuntime: orUnknown(n.Status.NodeInfo.ContainerRuntimeVersion),
		})
	}
	return out, nil
}

// nodeStatus is kubectl's STATUS: the Ready condition read as Ready or
// NotReady, Unknown without one, and SchedulingDisabled when cordoned.
func nodeStatus(n *corev1.Node) string {
	status := "Unknown"
	for _, c := range n.Status.Conditions {
		if c.Type != corev1.NodeReady {
			continue
		}
		status = "NotReady"
		if c.Status == corev1.ConditionTrue {
			status = "Ready"
		}
	}
	if n.Spec.Unschedulable {
		status += ",SchedulingDisabled"
	}
	return status
}

// nodeRoles is kubectl's ROLES: every node-role.kubernetes.io/<role>
// label and the value of kubernetes.io/role, sorted without repeats.
func nodeRoles(n *corev1.Node) string {
	var roles []string
	for k, v := range n.Labels {
		switch {
		case strings.HasPrefix(k, nodeRolePrefix):
			if role := strings.TrimPrefix(k, nodeRolePrefix); role != "" {
				roles = append(roles, role)
			}
		case k == nodeRoleLabel && v != "":
			roles = append(roles, v)
		}
	}
	if len(roles) == 0 {
		return "<none>"
	}
	slices.Sort(roles)
	return strings.Join(slices.Compact(roles), ",")
}

// nodeAddress is the node's first address of type t, "<none>" without one.
func nodeAddress(n *corev1.Node, t corev1.NodeAddressType) string {
	for _, a := range n.Status.Addresses {
		if a.Type == t {
			return a.Address
		}
	}
	return "<none>"
}

// nodeKernel is KERNEL-VERSION as a current API server prints it: the
// kernel, then the architecture in parentheses when the kubelet names one.
func nodeKernel(n *corev1.Node) string {
	info := n.Status.NodeInfo
	if info.KernelVersion == "" {
		return "<unknown>"
	}
	if info.Architecture == "" {
		return info.KernelVersion
	}
	return info.KernelVersion + " (" + info.Architecture + ")"
}

func orUnknown(s string) string {
	if s == "" {
		return "<unknown>"
	}
	return s
}
