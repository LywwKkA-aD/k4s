package dash

import "testing"

// TestK3sWithoutKubeSystemSaysSo: on k3s, a panel 6 hidden because
// kube-system is out of reach carries the probe for it; off k3s it has
// none to offer.
func TestK3sWithoutKubeSystemSaysSo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		c      cluster
		scope  Scope
		hidden string
		canI   string
	}{
		{name: "k3s scoped to another namespace", c: busyK3s(fixedNow), scope: Scope{Namespace: "shop"},
			hidden: "no kube-system access", canI: "kubectl auth can-i list deployments -n kube-system"},
		{name: "not k3s", c: vanillaKind(fixedNow), hidden: "not k3s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := tickAt(t, newAPIServer(t, tt.c), NewSnapshot(tt.scope), 0)
			canI := ""
			if !s.K3s.CanI.IsZero() {
				canI = s.K3s.CanI.String()
			}
			if s.K3s.Shown || s.K3s.Hidden != tt.hidden || canI != tt.canI {
				t.Fatalf("k3s = shown %v hidden %q can-i %q; want %q and %q", s.K3s.Shown, s.K3s.Hidden, s.K3s.CanI, tt.hidden, tt.canI)
			}
		})
	}
}

// TestNodePodCountsNameTheirNamespace: listed in one namespace, the pods
// per node count only its pods, and the nodes panel says which.
func TestNodePodCountsNameTheirNamespace(t *testing.T) {
	t.Parallel()

	for _, ns := range []string{"", "shop"} {
		s := tickAt(t, newAPIServer(t, busyK3s(fixedNow)), NewSnapshot(Scope{Namespace: ns}), 0)
		if s.Nodes.PodsNamespace != ns {
			t.Fatalf("scope %q: pods namespace %q", ns, s.Nodes.PodsNamespace)
		}
	}
}
