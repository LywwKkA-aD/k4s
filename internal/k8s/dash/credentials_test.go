package dash

import (
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	ktesting "k8s.io/client-go/testing"
)

// pluginErr is client-go's error for an exec credential plugin that failed
// without a terminal.
var pluginErr = errors.New("getting credentials: exec: executable /home/dev/bin/exec-plugin.sh failed with exit code 1")

// pluginText is how every list words pluginErr (k8s.Classify).
const pluginText = "credentials: plugin exec-plugin.sh failed (exit 1) · log in with kubectl in a terminal, then press r"

// credentials makes every request of an apiserver fail as a failed exec
// plugin would while out is set, and counts the attempts: each one would
// have run the plugin.
type credentials struct {
	out   atomic.Bool
	tries atomic.Int64
}

func failCredentials(t *testing.T, a *apiserver) *credentials {
	t.Helper()
	c := &credentials{}
	c.out.Store(true)
	a.cs.PrependReactor("*", "*", func(ktesting.Action) (bool, runtime.Object, error) {
		if !c.out.Load() {
			return false, nil, nil
		}
		c.tries.Add(1)
		return true, nil, pluginErr
	})
	rc, err := rest.UnversionedRESTClientFor(&rest.Config{
		Host: a.src.Host, QPS: 1000, Burst: 1000,
		ContentConfig: rest.ContentConfig{NegotiatedSerializer: tableCodecs()},
		WrapTransport: func(rt http.RoundTripper) http.RoundTripper {
			return roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if !c.out.Load() {
					return rt.RoundTrip(r)
				}
				c.tries.Add(1)
				return nil, pluginErr
			})
		},
	})
	if err != nil {
		t.Fatalf("rest client: %v", err)
	}
	a.src.REST = rc
	return c
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCredentialFailureLeadsTheVerdict(t *testing.T) {
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	failCredentials(t, a)
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)

	if s.Auth != 1 {
		t.Fatalf("auth = %d, want 1 after one refresh without credentials", s.Auth)
	}
	if s.Verdict.Auth != pluginText {
		t.Fatalf("verdict auth = %q, want %q", s.Verdict.Auth, pluginText)
	}
	if s.Verdict.AllClear || !strings.Contains(s.Verdict.String(), pluginText) {
		t.Fatalf("verdict = %q, want the credential failure in it", s.Verdict.String())
	}
	if s.Nodes.Metrics.State == StateAbsent {
		t.Fatal("metrics read as not served while no request could be made")
	}
	if len(s.Next) == 0 || s.Next[0].Cmd.String() != "kubectl auth whoami" || s.Next[0].Sev != SevFailing {
		t.Fatalf("next = %v, want kubectl auth whoami first", s.Next)
	}
	for _, sg := range s.Next {
		if strings.Contains(sg.Cmd.String(), "api-resources") {
			t.Fatalf("next suggests %q while metrics were never asked", sg.Cmd)
		}
	}
}

func TestCredentialsThatWorkAgainClearTheVerdict(t *testing.T) {
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	c := failCredentials(t, a)
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)
	c.out.Store(false)
	s = fetcher(a).Fetch(t.Context(), MakePlan(s.PlanInput(5*sec, true, true, watching)), s)
	if s.Auth != 0 || s.Verdict.Auth != "" {
		t.Fatalf("auth = %d, verdict auth %q after a refresh that answered", s.Auth, s.Verdict.Auth)
	}
	for _, sg := range s.Next {
		if sg.Cmd.String() == "kubectl auth whoami" {
			t.Fatal("the login suggestion outlived the credential failure")
		}
	}
}

func TestOneUnauthorizedSourceIsNotACredentialFailure(t *testing.T) {
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	a.failTyped("list events", pluginErr)
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)
	if s.Auth != 0 || s.Verdict.Auth != "" {
		t.Fatalf("auth = %d, verdict auth %q: other sources answered", s.Auth, s.Verdict.Auth)
	}
	if s.Events.Avail.State != StateUnauthorized {
		t.Fatalf("events = %v, want unauthorized", s.Events.Avail.State)
	}
}
