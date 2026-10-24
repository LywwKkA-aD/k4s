package dash

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	ktesting "k8s.io/client-go/testing"

	"github.com/LywwKkA-aD/k4s/internal/k8s/k8stest"
)

// errPlugin is client-go's error for an exec credential plugin that failed
// without a terminal.
var errPlugin = errors.New("getting credentials: exec: executable /home/dev/bin/exec-plugin.sh failed with exit code 1")

// pluginText is how every list words errPlugin (k8s.Classify).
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
		return true, nil, errPlugin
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
				return nil, errPlugin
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
	a.failTyped("list events", errPlugin)
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)
	if s.Auth != 0 || s.Verdict.Auth != "" {
		t.Fatalf("auth = %d, verdict auth %q: other sources answered", s.Auth, s.Verdict.Auth)
	}
	if s.Events.Avail.State != StateUnauthorized {
		t.Fatalf("events = %v, want unauthorized", s.Events.Avail.State)
	}
}

func TestCredentialFailureBacksOff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		auth int
		next time.Duration
	}{
		{auth: 1, next: 30 * sec},
		{auth: 2, next: time.Minute},
		{auth: 3, next: 2 * time.Minute},
		{auth: 4, next: 4 * time.Minute},
		{auth: 5, next: 5 * time.Minute},
		{auth: 40, next: 5 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.auth), func(t *testing.T) {
			t.Parallel()
			p := MakePlan(PlanInput{Watch: true, Focus: watching, Auth: tt.auth})
			if p.Next != tt.next || !p.Login || p.Slowed {
				t.Fatalf("next %v login %v slowed %v, want %v, login and not slowed", p.Next, p.Login, p.Slowed, tt.next)
			}
			if forced := MakePlan(PlanInput{Watch: true, Force: true, Focus: watching, Auth: tt.auth}); len(forced.Due) != len(p.Due) {
				t.Fatalf("r makes %d due, a tick %d: r must ask for everything", len(forced.Due), len(p.Due))
			}
		})
	}
	if p := MakePlan(PlanInput{Watch: true, Focus: watching}); p.Login || p.Next != base {
		t.Fatalf("with credentials: next %v login %v", p.Next, p.Login)
	}
}

// TestWithoutCredentialsOneRequestProbes: once a refresh met a credential
// failure, the next ones, r included, ask one request first and stop
// there while it fails, so the plugin runs once per refresh; when it
// answers, the rest follows in the same refresh.
func TestWithoutCredentialsOneRequestProbes(t *testing.T) {
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	c := failCredentials(t, a)
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)
	for i, force := range []bool{false, true} {
		before := c.tries.Load()
		s = fetcher(a).Fetch(t.Context(), MakePlan(s.PlanInput(time.Duration(i+1)*time.Minute, true, force, watching)), s)
		if got := c.tries.Load() - before; got != 1 {
			t.Fatalf("refresh %d (force %v) tried %d requests, want 1", i, force, got)
		}
	}
	if s.Auth != 3 || s.Verdict.Auth != pluginText {
		t.Fatalf("auth = %d, verdict %q", s.Auth, s.Verdict.Auth)
	}
	c.out.Store(false)
	s = fetcher(a).Fetch(t.Context(), MakePlan(s.PlanInput(3*time.Minute, true, true, watching)), s)
	if s.Auth != 0 || s.Pods.Avail.State != StateOK || s.Nodes.Avail.State != StateOK || s.Pods.Total == 0 {
		t.Fatalf("after login: auth %d pods %v (%d) nodes %v", s.Auth, s.Pods.Avail.State, s.Pods.Total, s.Nodes.Avail.State)
	}
}

// TestLostCredentialsLookUpNothing: the refresh that first meets a
// credential failure runs what was due and no typed lookups for the rows
// it still shows: each would run the plugin again.
func TestLostCredentialsLookUpNothing(t *testing.T) {
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)
	c := failCredentials(t, a)
	p := MakePlan(s.PlanInput(10*sec, true, true, watching))
	s = fetcher(a).Fetch(t.Context(), p, s)
	if got := c.tries.Load(); got != int64(len(p.Due)) {
		t.Fatalf("tried %d requests, want the %d due and no lookups", got, len(p.Due))
	}
	if s.Auth != 1 {
		t.Fatalf("auth = %d, want 1", s.Auth)
	}
}

// TestAHangingPluginIsAskedOnce: with an exec credential plugin, a refresh
// after one where every request timed out probes first, and a probe that
// times out (a plugin waiting on a browser, an API gone) holds the rest
// back as stale: the plugin is not launched for every source.
func TestAHangingPluginIsAskedOnce(t *testing.T) {
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	a.src.Exec = true
	s := tickAt(t, a, NewSnapshot(Scope{}), 0)
	s.Failures = 1
	a.override("/", k8stest.Hang())
	a.take()
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	s = fetcher(a).Fetch(ctx, MakePlan(s.PlanInput(10*sec, true, false, watching)), s)
	if log := a.take(); len(log) != 1 || s.Requests != 1 {
		t.Fatalf("a timed-out probe let %d requests out (snapshot counts %d), want 1", len(log), s.Requests)
	}
	if d := s.Workloads.Deploy.Avail.State; d != StateStale || s.Pods.Avail.State != StateStale || s.Failures != 2 {
		t.Fatalf("deployments %v pods %v failures %d, want stale and a longer backoff", d, s.Pods.Avail.State, s.Failures)
	}
}

// TestACredentialPluginIsAskedOnceFirst: with an exec credential plugin
// the first refresh asks one request before the rest, and a plugin that
// keeps failing runs a few times in five minutes, not twice a second.
func TestACredentialPluginIsAskedOnceFirst(t *testing.T) {
	t.Parallel()

	a := newAPIServer(t, busyK3s(fixedNow))
	c := failCredentials(t, a)
	a.src.Exec = true
	f := fetcher(a)
	s := NewSnapshot(Scope{})
	// The view arms the next tick from the plan after each answer.
	for now := time.Duration(0); now < 5*time.Minute; {
		s = f.Fetch(t.Context(), MakePlan(s.PlanInput(now, true, false, watching)), s)
		now += MakePlan(s.PlanInput(now, true, false, watching)).Next
	}
	if got := c.tries.Load(); got > 4 {
		t.Fatalf("the plugin ran %d times in five minutes, want at most 4", got)
	}
	// What the probe kept from being asked failed as it would have: no
	// panel reads as still waiting for its first answer.
	if s.Pods.Avail.State != StateUnauthorized || s.Nodes.Avail.State != StateUnauthorized || s.Requests != 1 {
		t.Fatalf("pods %v nodes %v after %d requests, want unauthorized after one", s.Pods.Avail.State, s.Nodes.Avail.State, s.Requests)
	}
	if s.Verdict.Auth != pluginText {
		t.Fatalf("verdict auth = %q", s.Verdict.Auth)
	}
}
