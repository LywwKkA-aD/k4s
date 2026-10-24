package dashboard_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// tq8vn is a pod busyK3s lists in panel 7, which names no container.
const (
	tq8vn    = "payments-api-5f7b8c9d4-tq8vn"
	tq8vnRow = "kubectl describe pod " + tq8vn + " -n shop"
)

// TestLogsOnARowThatNamesItsContainer: a problem pod row names the
// container the typed lookup found failing, and l streams that one at
// once, without asking the cluster again.
func TestLogsOnARowThatNamesItsContainer(t *testing.T) {
	t.Parallel()

	const xk2lp = "payments-worker-6c9f7d8b5-xk2lp"
	named := func() dash.Snapshot {
		s := busyK3s()
		problems := slices.Clone(s.Pods.Problems)
		for i := range problems {
			if problems[i].Key.Name == xk2lp {
				problems[i].Container = "worker"
			}
		}
		s.Pods.Problems = problems
		return s
	}
	_, out := press(t, mount(t, newFeed(named), wideW, wideH), "3", "down", "l")
	want := views.TailPromptRequestMsg{
		Namespace: "shop", Pods: []string{xk2lp}, Container: "worker",
		Target: views.ResourceRef{Kind: "pod", Namespace: "shop", Name: xk2lp},
	}
	if !tuitest.Contains(out, want) {
		t.Fatalf("want %+v in:\n%s", want, tuitest.Describe(out))
	}
}

// TestLogsOnARowWithoutAContainer: a pod row that names no container
// (panel 7, a pod the typed lookup has not reached) looks the pod up as
// :pods does: several containers open the picker, one the tail prompt
// with it named, and a pod that is gone says so. kubectl logs would
// otherwise stop at "a container name must be specified".
func TestLogsOnARowWithoutAContainer(t *testing.T) {
	t.Parallel()

	ref := views.ResourceRef{Kind: "pod", Namespace: "shop", Name: tq8vn}
	cases := []struct {
		name   string
		objs   []runtime.Object
		check  func(t *testing.T, out []tea.Msg)
		status string
	}{
		{
			name: "several containers open the picker",
			objs: []runtime.Object{tuitest.Pod("shop", tq8vn, nil, "web", "tailer")},
			check: func(t *testing.T, out []tea.Msg) {
				got, ok := tuitest.Find[views.ContainerPromptRequestMsg](out)
				if !ok || got.Namespace != "shop" || got.Target != ref || got.NextKind != "logs" || got.Detached ||
					!slices.Equal(got.Pods, []string{tq8vn}) || !slices.Equal(got.Containers, []string{"web", "tailer"}) {
					t.Fatalf("picker request = %+v (found %v):\n%s", got, ok, tuitest.Describe(out))
				}
			},
		},
		{
			name: "one container opens the tail prompt",
			objs: []runtime.Object{tuitest.Pod("shop", tq8vn, nil, "web")},
			check: func(t *testing.T, out []tea.Msg) {
				want := views.TailPromptRequestMsg{Namespace: "shop", Pods: []string{tq8vn}, Container: "web", Target: ref}
				if !tuitest.Contains(out, want) {
					t.Fatalf("want %+v in:\n%s", want, tuitest.Describe(out))
				}
			},
		},
		{name: "a pod that is gone", status: "pod shop/" + tq8vn + " is gone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := tuitest.NewFakeClient(t, tuitest.WithObjects(tc.objs...))
			m := onRow(t, mountOn(t, c, newFeed(busyK3s), wideW, wideH), "7", tq8vnRow)
			_, out := press(t, m, "l")
			if tc.check != nil {
				tc.check(t, out)
				return
			}
			if msg, ok := tuitest.Find[views.StatusMsg](out); !ok || !strings.Contains(msg.Text, tc.status) {
				t.Fatalf("status %q, want %q:\n%s", msg.Text, tc.status, tuitest.Describe(out))
			}
		})
	}
}
