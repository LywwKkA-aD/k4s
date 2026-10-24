package services_test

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

// wideServices are 30 services in two namespaces: ClusterIPs and
// LoadBalancers with a long hostname and many ports. ids are the name
// prefixes that tell them apart, in table order.
func wideServices() (objs []runtime.Object, ids []string) {
	tails := []string{"web", "payments-gateway-for-the-eu-region", "api", "kube-dns"}
	objs = make([]runtime.Object, 0, 32)
	objs = append(objs, tuitest.Namespace(shop), tuitest.Namespace("zone"))
	for i := range 30 {
		ns := shop
		if i >= 20 {
			ns = "zone"
		}
		svc := tuitest.Service(ns, fmt.Sprintf("s%02d-%s", i, tails[i%len(tails)]), 80, nil)
		if i%3 == 0 {
			svc.Spec.Type = corev1.ServiceTypeLoadBalancer
			svc.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{
				Hostname: "a1b2c3d4e5f6-" + strings.Repeat("x", 30) + ".elb.eu-west-1.amazonaws.com",
			}}
			for p := range int32(4) {
				svc.Spec.Ports = append(svc.Spec.Ports, corev1.ServicePort{Name: fmt.Sprint("p", p), Port: 8000 + p, NodePort: 30000 + p, Protocol: corev1.ProtocolTCP})
			}
		}
		objs = append(objs, svc)
		ids = append(ids, fmt.Sprintf("s%02d", i))
	}
	return objs, ids
}

// TestRowsAreOneLineAtEveryWidth: from 40 to 250 columns every row is one
// screen line, the table fits the screen and the cursor row shows.
func TestRowsAreOneLineAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, ns := range []string{"", shop} {
		t.Run("namespace "+ns, func(t *testing.T) {
			t.Parallel()
			objs, ids := wideServices()
			if ns != "" {
				ids = ids[:20]
			}
			m, _ := clocked(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), ns)
			m, _ = tuitest.Mount(t, m, 120, bodyHeight)
			tuitest.CheckListLayout(t, m, bodyHeight, ids)
		})
	}
}

// TestIPsAreWholeOrGone: at 120 columns across every namespace the IPs
// and ports show whole; at 80 CLUSTER-IP leaves rather than show a cut
// address, and PORT(S) still starts with the first port.
func TestIPsAreWholeOrGone(t *testing.T) {
	t.Parallel()

	objs := make([]runtime.Object, 0, 5)
	objs = append(objs, tuitest.Namespace("k4s-demo"), tuitest.Namespace("kube-system"))
	lb := tuitest.Service("k4s-demo", "nginx-lb", 8090, nil)
	lb.Spec.Type, lb.Spec.ClusterIP = corev1.ServiceTypeLoadBalancer, "10.43.163.136"
	lb.Spec.Ports[0].NodePort = 31890
	lb.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{IP: "192.168.156.2"}}
	named := tuitest.Service("k4s-demo", "named-port", 80, nil)
	named.Spec.ClusterIP = "10.43.235.189"
	named.Spec.Ports = append(named.Spec.Ports, corev1.ServicePort{Port: 8443, Protocol: corev1.ProtocolTCP})
	traefik := tuitest.Service("kube-system", "traefik", 80, nil)
	traefik.Spec.Type, traefik.Spec.ClusterIP = corev1.ServiceTypeLoadBalancer, "10.43.17.172"
	traefik.Spec.Ports = []corev1.ServicePort{
		{Port: 80, NodePort: 30080, Protocol: corev1.ProtocolTCP},
		{Port: 443, NodePort: 30443, Protocol: corev1.ProtocolTCP},
	}
	traefik.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{IP: "192.168.156.2"}}
	objs = append(objs, lb, named, traefik)

	cases := []struct {
		width       int
		wantCluster bool
	}{
		{width: 120, wantCluster: true},
		{width: 80, wantCluster: false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.width), func(t *testing.T) {
			t.Parallel()
			m, _ := clocked(tuitest.NewFakeClient(t, tuitest.WithObjects(objs...)), "")
			m, _ = tuitest.Mount(t, m, tc.width, bodyHeight)
			screen := tuitest.Screen(m)
			if got := strings.Contains(screen, "10.43.163.136"); got != tc.wantCluster {
				t.Errorf("CLUSTER-IP shown = %v, want %v:\n%s", got, tc.wantCluster, screen)
			}
			if strings.Contains(screen, "10.43.163…") || !strings.Contains(screen, "192.168.156.2") {
				t.Errorf("an IP is cut:\n%s", screen)
			}
			ports := "80:30080/TCP,443:30443/TCP"
			if !tc.wantCluster {
				ports = "80:30080/TCP"
			}
			if !strings.Contains(screen, ports) {
				t.Errorf("PORT(S) lacks %s:\n%s", ports, screen)
			}
		})
	}
}
