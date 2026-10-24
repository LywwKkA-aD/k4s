package describe_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/describe"
)

// refuseGet makes RBAC refuse reading a pod, worded as the apiserver
// words it.
func refuseGet() tuitest.FakeOption {
	return tuitest.WithReactor("get", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		denial := errors.New(`User "u" cannot get resource "pods" in API group "" in the namespace "` + a.GetNamespace() + `"`)
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, tuitest.PodWeb1, denial)
	})
}

func TestDescribeRendersEachKind(t *testing.T) {
	t.Parallel()

	demo := tuitest.NamespaceDemo
	cases := []struct {
		kind    describe.Kind
		name    string
		kubectl string
		want    []string
	}{
		{
			kind: describe.KindPod, name: tuitest.PodWeb1,
			kubectl: "kubectl describe pod web-1 -n demo",
			want:    []string{"Name:", tuitest.PodWeb1, "Namespace:", "Containers:", tuitest.ContainerNginx},
		},
		{
			kind: describe.KindDeployment, name: tuitest.DeploymentWeb,
			kubectl: "kubectl describe deployment web -n demo",
			want:    []string{"Name:", tuitest.DeploymentWeb, tuitest.ContainerNginx},
		},
		{
			kind: describe.KindService, name: tuitest.ServiceWeb,
			kubectl: "kubectl describe service web -n demo",
			want:    []string{"Name:", tuitest.ServiceWeb, "80"},
		},
	}
	for _, tc := range cases {
		t.Run(string(tc.kind), func(t *testing.T) {
			t.Parallel()
			m := describe.New(tuitest.NewFakeClient(t), tc.kind, demo, tc.name)
			if !strings.Contains(tuitest.Screen(m), "loading describe") {
				t.Errorf("before the fetch: %q", tuitest.Screen(m))
			}
			m, _ = tuitest.Mount(t, m, 120, 60)
			screen := tuitest.Screen(m)
			for _, w := range tc.want {
				if !strings.Contains(screen, w) {
					t.Errorf("screen lacks %q:\n%s", w, screen)
				}
			}
			if got := m.Command().String(); got != tc.kubectl {
				t.Errorf("Command = %q, want %q", got, tc.kubectl)
			}
			if got := m.Title(); got != string(tc.kind)+" · "+tc.name+" · built-in" {
				t.Errorf("Title = %q for content that fits", got)
			}
		})
	}
}

// TestDescribeCommandScope: a cluster-scoped object (a node, from :nodes
// or an event about it) is described without -n, which kubectl would
// reject empty.
func TestDescribeCommandScope(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind      describe.Kind
		namespace string
		name      string
		want      string
	}{
		{kind: "node", name: "node-1", want: "kubectl describe node node-1"},
		{kind: "replicaset", namespace: "demo", name: "web-7d4b9c", want: "kubectl describe replicaset web-7d4b9c -n demo"},
		{kind: "helmchart.helm.cattle.io", namespace: "kube-system", name: "traefik", want: "kubectl describe helmchart.helm.cattle.io traefik -n kube-system"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()
			if got := describe.New(nil, tc.kind, tc.namespace, tc.name).Command().String(); got != tc.want {
				t.Errorf("Command = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestDescribeCommandRefusesNamesKubectlWouldMisread: a name from the
// cluster that reads as a flag gives no command, so y never copies
// `kubectl describe pod --server=https://evil`.
func TestDescribeCommandRefusesNamesKubectlWouldMisread(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		kind      describe.Kind
		namespace string
		object    string
	}{
		{name: "name", kind: describe.KindPod, namespace: "demo", object: "--server=https://evil"},
		{name: "namespace", kind: describe.KindPod, namespace: "--kubeconfig=/tmp/evil", object: "web"},
		{name: "kind", kind: "--server=https://evil", namespace: "demo", object: "web"},
		{name: "cluster-scoped name", kind: "node", object: "-shttps://evil"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := describe.New(nil, tc.kind, tc.namespace, tc.object).Command(); !got.IsZero() {
				t.Errorf("Command = %q, want none", got.String())
			}
		})
	}
}

func TestDescribeFailures(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		m    describe.Model
		want string
	}{
		{name: "no kubeconfig", m: describe.New(nil, describe.KindPod, "demo", "x"), want: "no kubeconfig"},
		{name: "missing object", m: describe.New(tuitest.NewFakeClient(t), describe.KindPod, "demo", "nope"), want: "pod demo/nope not found: it was deleted"},
		{
			name: "refused", m: describe.New(tuitest.NewFakeClient(t, refuseGet()), describe.KindPod, "demo", tuitest.PodWeb1),
			want: "forbidden: get pods in demo · kubectl auth can-i get pods -n demo",
		},
		{name: "a kind only kubectl describes", m: describe.New(tuitest.NewFakeClient(t), describe.Kind("secret"), "demo", "x"), want: "describe secret needs kubectl"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, _ := tuitest.Mount(t, tc.m, 100, 20)
			if screen := tuitest.Screen(m); !strings.Contains(screen, tc.want) {
				t.Errorf("screen = %q, want %q", screen, tc.want)
			}
			if strings.Contains(m.Title(), "·  ") || strings.Contains(m.Title(), "more") {
				t.Errorf("failed describe shows a scroll hint: %q", m.Title())
			}
		})
	}
}

// TestDescribeScrollIndicator: the title says where the view is, and is
// as wide at every line, so the header around it never gains or drops a
// part while scrolling.
func TestDescribeScrollIndicator(t *testing.T) {
	t.Parallel()

	m, _ := tuitest.Mount(t, describe.New(tuitest.NewFakeClient(t), describe.KindPod, tuitest.NamespaceDemo, tuitest.PodMulti), 80, 5)
	top := m.Title()
	if !strings.HasSuffix(top, "· top") {
		t.Errorf("long content at the top: Title = %q", top)
	}
	for i := 0; i < 200 && !strings.HasSuffix(m.Title(), "· end"); i++ {
		m, _ = tuitest.Drive(t, m, tuitest.Press("down"))
		got := m.Title()
		if ansi.StringWidth(got) != ansi.StringWidth(top) {
			t.Fatalf("Title %q is %d cells, at the top %q is %d", got, ansi.StringWidth(got), top, ansi.StringWidth(top))
		}
		if !strings.HasSuffix(got, "%") && !strings.HasSuffix(got, "· end") {
			t.Fatalf("scrolled into the middle: Title = %q", got)
		}
	}
	if got := m.Title(); !strings.HasSuffix(got, "· end") {
		t.Errorf("scrolled to the bottom: Title = %q", got)
	}
}

func TestDescribeRefresh(t *testing.T) {
	t.Parallel()

	m, _ := tuitest.Mount(t, describe.New(tuitest.NewFakeClient(t), describe.KindPod, tuitest.NamespaceDemo, tuitest.PodWeb1), 100, 40)
	_, out := tuitest.Step(t, m, tuitest.Press("r"))
	if len(out) != 1 {
		t.Errorf("r should refetch once:\n%s", tuitest.Describe(out))
	}

	offline := describe.New(nil, describe.KindPod, "demo", "x")
	if _, out := tuitest.Step(t, offline, tuitest.Press("r")); len(out) != 0 {
		t.Errorf("r without a client fetched:\n%s", tuitest.Describe(out))
	}
	if cmd := offline.Init(); cmd != nil {
		t.Error("Init without a client should not fetch")
	}
}

func TestDescribeStaticContract(t *testing.T) {
	t.Parallel()

	m := describe.New(nil, describe.KindService, "demo", "web")
	if m.CapturesKeys() || m.Close() != nil {
		t.Error("describe is read-only and owns nothing")
	}
	if got := strings.Join(tuitest.HelpKeys(m), " "); got != "↑↓/pgup/pgdn / n/N r" {
		t.Errorf("help keys = %q, want scroll, search, next/prev and refresh", got)
	}
}
