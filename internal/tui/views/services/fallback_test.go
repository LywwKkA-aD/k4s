package services_test

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	"github.com/LywwKkA-aD/k4s/internal/tui/async/asynctest"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views/services"
)

// denyAllNamespaces makes RBAC refuse a service list across every
// namespace; lists in one namespace go through.
func denyAllNamespaces() tuitest.FakeOption {
	return denyAllNamespacesWhile(func() bool { return true })
}

// denyAllNamespacesWhile is denyAllNamespaces while on reports true.
func denyAllNamespacesWhile(on func() bool) tuitest.FakeOption {
	return tuitest.WithReactor("list", "services", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() != "" || !on() {
			return false, nil, nil
		}
		denial := errors.New(`User "u" cannot list resource "services" in API group "" at the cluster scope`)
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "services"}, "", denial)
	})
}

// TestFallbackAfterRowsDropsThem: RBAC refusing -A after a list went
// through moves the view to the context's namespace, and until that
// namespace's first list nothing draws or keeps a row of every namespace.
func TestFallbackAfterRowsDropsThem(t *testing.T) {
	t.Parallel()

	var denied atomic.Bool
	objs := append(tuitest.DemoObjects(), tuitest.Service(tuitest.NamespaceSystem, "kube-dns", 53, nil))
	c := tuitest.NewFakeClient(t, tuitest.WithObjects(objs...), denyAllNamespacesWhile(denied.Load))
	c.ContextNamespace = tuitest.NamespaceDemo
	m, _ := clocked(c, "")
	m, _ = tuitest.Mount(t, m, width, height)
	if !strings.Contains(tuitest.Screen(m), "kube-dns") {
		t.Fatalf("the first list lacks kube-dns:\n%s", tuitest.Screen(m))
	}
	denied.Store(true)
	m, out := tuitest.Step(t, m, tuitest.Press("r"))
	if len(out) != 1 {
		t.Fatalf("r sent %d messages, want the list reply:\n%s", len(out), tuitest.Describe(out))
	}
	m, _ = tuitest.Step(t, m, out[0])
	m, _ = tuitest.Step(t, m, tuitest.Resize(width, height))
	if screen := tuitest.Screen(m); strings.Contains(screen, "kube-dns") {
		t.Errorf("the namespace view draws a row of every namespace:\n%s", screen)
	}
	if got := m.State().Selected; got != "" {
		t.Errorf("State().Selected = %q before the namespace's first list, want none", got)
	}
}

// TestForbiddenClusterWide is M4.3's fallback: with a context namespace the
// view lands there with its rows, command and a hint; without one the
// error points at :ns. Either status is about the can-i, which the root
// decorates; the error body spells it out decorated for the session.
func TestForbiddenClusterWide(t *testing.T) {
	t.Parallel()

	const canI = "kubectl auth can-i list services -A"
	cases := []struct {
		name        string
		contextNS   string
		level       status.Level
		want        string
		wantCommand string
		wantScreen  string
	}{
		{
			name: "context namespace", contextNS: tuitest.NamespaceDemo, level: status.Warn,
			want:        "cluster-wide list forbidden; showing demo · " + stale.CopyCanI,
			wantCommand: "kubectl get services -n demo",
			wantScreen:  "ClusterIP",
		},
		{
			name: "no context namespace", level: status.Error,
			want:        "forbidden: list services in all namespaces · :ns <name> picks one · " + stale.CopyCanI,
			wantCommand: "kubectl get services -A",
			wantScreen:  "services unavailable: forbidden: list services in all namespaces · :ns <name> picks one · " + tuitest.Pinned + " auth can-i list services -A",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := tuitest.NewFakeClient(t, denyAllNamespaces())
			c.ContextNamespace = tc.contextNS
			m := services.New(c, "", services.WithClock(asynctest.NewClock(epoch)), services.WithSession(tuitest.PinnedSession()))
			m, out := tuitest.Mount(t, m, width, height)
			got := tuitest.Statuses(out)
			if len(got) != 1 || got[0].Level != tc.level || got[0].Text != tc.want || got[0].Cmd.String() != canI {
				t.Errorf("statuses %+v, want one %v %q about %q", got, tc.level, tc.want, canI)
			}
			if got := m.Command().String(); got != tc.wantCommand {
				t.Errorf("Command = %q, want %q", got, tc.wantCommand)
			}
			screen := tuitest.Screen(m)
			if !strings.Contains(strings.Join(strings.Fields(screen), " "), tc.wantScreen) {
				t.Errorf("screen lacks %q:\n%s", tc.wantScreen, screen)
			}
			if tc.contextNS != "" && (strings.Contains(screen, "NAMESPACE") || !strings.Contains(screen, tuitest.ServiceWeb)) {
				t.Errorf("want the demo services without a NAMESPACE column:\n%s", screen)
			}
		})
	}
}
