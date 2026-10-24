package stale_test

import (
	"errors"
	"net"
	"net/url"
	"syscall"
	"testing"

	tea "charm.land/bubbletea/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// restricted is a session started with --kubeconfig: a bare kubectl in the
// same shell would ask another cluster, or another user.
var restricted = kubectl.Session{Kubeconfig: []string{"/home/u/.kube/restricted"}, KubeconfigFlag: true}

// listForbidden is RBAC refusing to list resource in ns ("" for all).
func listForbidden(resource, ns string) error {
	scope := "at the cluster scope"
	if ns != "" {
		scope = `in the namespace "` + ns + `"`
	}
	denial := errors.New(`User "u" cannot list resource "` + resource + `" in API group "" ` + scope)
	return &k8s.CallError{Verb: "list", Resource: resource, Namespace: ns,
		Err: apierrors.NewForbidden(schema.GroupResource{Resource: resource}, "", denial)}
}

func refused(host string) error {
	return &k8s.CallError{Verb: "list", Resource: "pods", Err: &url.Error{
		Op: "Get", URL: "https://" + host + "/api/v1/pods?limit=500",
		Err: &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED},
	}}
}

func TestDescribe(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		err     error
		session kubectl.Session
		want    string
	}{
		{name: "no error", err: nil, want: ""},
		{name: "plain", err: errDown, want: "list pods: connection refused"},
		{
			name: "forbidden in a namespace",
			err:  listForbidden("pods", "demo"),
			want: "forbidden: list pods in demo · kubectl auth can-i list pods -n demo",
		},
		{
			name: "forbidden across all namespaces points at :ns",
			err:  listForbidden("pods", ""),
			want: "forbidden: list pods in all namespaces · :ns <name> picks one · kubectl auth can-i list pods -A",
		},
		{
			name: "the can-i is decorated for the session",
			err:  listForbidden("pods", ""), session: restricted,
			want: "forbidden: list pods in all namespaces · :ns <name> picks one · " +
				"kubectl --kubeconfig /home/u/.kube/restricted auth can-i list pods -A",
		},
		{name: "unreachable", err: refused("10.0.0.1:6443"), session: restricted, want: "API unreachable: 10.0.0.1:6443"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := stale.Describe(tc.err, tc.session); got != tc.want {
				t.Errorf("Describe = %q, want %q", got, tc.want)
			}
		})
	}
}

// said is the one status cmd emits, as a StatusAboutMsg; a plain
// StatusMsg comes back with no command.
func said(t *testing.T, cmd tea.Cmd) views.StatusAboutMsg {
	t.Helper()
	msgs := tuitest.Collect(t, cmd)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages %v, want one status", len(msgs), msgs)
	}
	switch msg := msgs[0].(type) {
	case views.StatusMsg:
		return views.StatusAboutMsg{StatusMsg: msg}
	case views.StatusAboutMsg:
		return msg
	}
	t.Fatalf("got %T, want a status", msgs[0])
	return views.StatusAboutMsg{}
}

// TestSayCarriesTheCanIAsACommand: a status never spells out a can-i the
// root has not decorated. It names it, and the command rides along as a
// StatusAboutMsg, which the root decorates for the footer and y.
func TestSayCarriesTheCanIAsACommand(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		prefix string
		err    error
		text   string
		cmd    string
	}{
		{
			name: "forbidden in a namespace", prefix: "logs of web: ",
			err:  listForbidden("pods", "demo"),
			text: "logs of web: forbidden: list pods in demo · " + stale.CopyCanI,
			cmd:  "kubectl auth can-i list pods -n demo",
		},
		{
			name: "forbidden across all namespaces points at :ns",
			err:  listForbidden("pods", ""),
			text: "forbidden: list pods in all namespaces · :ns <name> picks one · " + stale.CopyCanI,
			cmd:  "kubectl auth can-i list pods -A",
		},
		{name: "unreachable", err: refused("10.0.0.1:6443"), text: "API unreachable: 10.0.0.1:6443"},
		{name: "plain", prefix: "e: ", err: errDown, text: "e: list pods: connection refused"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := said(t, stale.Say(status.Error, tc.prefix, tc.err))
			if got.Level != status.Error || got.Text != tc.text || got.Cmd.String() != tc.cmd {
				t.Errorf("Say = %v %q about %q, want %q about %q", got.Level, got.Text, got.Cmd.String(), tc.text, tc.cmd)
			}
		})
	}
	if stale.Say(status.Error, "x: ", nil) != nil {
		t.Error("Say(nil) said something")
	}
}

// TestFoldSaysTheClassifiedText: the status names the refusal and carries
// its can-i; the error body spells the can-i out, decorated for the
// session.
func TestFoldSaysTheClassifiedText(t *testing.T) {
	t.Parallel()

	var h stale.Health
	h, cmd := h.Fold(listForbidden("services", "demo"))
	got := said(t, cmd)
	if got.Level != status.Error || got.Text != "forbidden: list services in demo · "+stale.CopyCanI ||
		got.Cmd.String() != "kubectl auth can-i list services -n demo" {
		t.Errorf("Fold said %v %q about %q", got.Level, got.Text, got.Cmd.String())
	}
	want := "forbidden: list services in demo · kubectl --kubeconfig /home/u/.kube/restricted auth can-i list services -n demo"
	if h.Text(restricted) != want {
		t.Errorf("Text = %q, want %q", h.Text(restricted), want)
	}
	if h, _ = h.Fold(nil); h.Text(restricted) != "" {
		t.Errorf("Text after a success = %q", h.Text(restricted))
	}
}

func TestBannerIsClassified(t *testing.T) {
	t.Parallel()

	h, _ := fold(t, nil, refused("10.0.0.1:6443"))
	if got, want := tuitest.Strip(h.Banner()), "stale: API unreachable: 10.0.0.1:6443 · r retry"; got != want {
		t.Errorf("Banner = %q, want %q", got, want)
	}
}

func TestFallback(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		err       error
		contextNS string
		want      string // the status; "" when there is no fallback
	}{
		{
			name: "forbidden across all namespaces, context names one",
			err:  listForbidden("pods", ""), contextNS: "demo",
			want: "cluster-wide list forbidden; showing demo · " + stale.CopyCanI,
		},
		{name: "context names none", err: listForbidden("pods", "")},
		{name: "forbidden in a namespace", err: listForbidden("pods", "other"), contextNS: "demo"},
		{name: "another error", err: errDown, contextNS: "demo"},
		{name: "no error", contextNS: "demo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			say, ok := stale.Fallback(tc.err, tc.contextNS)
			if ok != (tc.want != "") {
				t.Fatalf("Fallback ok = %v, want %v", ok, tc.want != "")
			}
			if !ok {
				return
			}
			got := said(t, say)
			if got.Level != status.Warn || got.Text != tc.want || got.Cmd.String() != "kubectl auth can-i list pods -A" {
				t.Errorf("Fallback said %v %q about %q, want %q", got.Level, got.Text, got.Cmd.String(), tc.want)
			}
		})
	}
}
