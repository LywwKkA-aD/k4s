package kubectltest_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
)

// recorder is a testing.TB that keeps what a gate reports instead of
// failing the test running it. Fatal and Skip end the goroutine, as the
// real ones do; call runs the gate on a goroutine of its own for that.
type recorder struct {
	testing.TB
	mu      sync.Mutex
	errs    []string
	logs    []string
	fatal   string
	skipped string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) { r.Error(fmt.Sprintf(format, args...)) }

func (r *recorder) Error(args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, fmt.Sprint(args...))
}

func (r *recorder) Logf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatalf(format string, args ...any) { r.Fatal(fmt.Sprintf(format, args...)) }

func (r *recorder) Fatal(args ...any) {
	r.mu.Lock()
	r.fatal = fmt.Sprint(args...)
	r.mu.Unlock()
	runtime.Goexit()
}

func (r *recorder) Skipf(format string, args ...any) {
	r.mu.Lock()
	r.skipped = fmt.Sprintf(format, args...)
	r.mu.Unlock()
	runtime.Goexit()
}

func call(t *testing.T, fn func(tb testing.TB)) *recorder {
	t.Helper()
	r := &recorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(r)
	}()
	<-done
	return r
}

// program stands kubectl in for a system program, so the gate's handling
// of exits, failures and streams is tested without a cluster.
func program(t *testing.T, name string) func(string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX programs only")
	}
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("no %s on PATH", name)
	}
	return func(string) (string, error) { return path, nil }
}

func newGate(t *testing.T, tb testing.TB, prog string) *kubectltest.Gate {
	t.Helper()
	return kubectltest.NewGate(tb, kubectltest.Config{
		Session:       kubectltest.PinnedSession("/clusters/demo config", "default"),
		StreamTimeout: 200 * time.Millisecond,
		LookPath:      program(t, prog),
	})
}

func TestGateRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prog    string
		cmd     kubectl.Cmd
		wantErr string
		wantLog string
	}{
		{name: "exit 0", prog: "true", cmd: kubectl.New("get", "pods", "-A")},
		{name: "non-zero exit", prog: "false", cmd: kubectl.New("get", "pods"), wantErr: "exited with status 1"},
		{name: "stream still running", prog: "yes", cmd: kubectl.New("logs", "-f", "web"), wantLog: "still streaming"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := call(t, func(tb testing.TB) { newGate(t, tb, tt.prog).Run(tb, tt.cmd) })
			if r.fatal != "" {
				t.Fatalf("fatal: %s", r.fatal)
			}
			if got := strings.Join(r.errs, "\n"); !strings.Contains(got, tt.wantErr) || (tt.wantErr == "" && got != "") {
				t.Errorf("errors %q, want %q", got, tt.wantErr)
			}
			if got := strings.Join(r.logs, "\n"); !strings.Contains(got, tt.wantLog) {
				t.Errorf("logs %q, want %q", got, tt.wantLog)
			}
		})
	}
}

func TestGateRunRefusesWithoutRunning(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cmd  kubectl.Cmd
		want string
	}{
		{"zero", kubectl.Cmd{}, "no command"},
		{"writing verb", kubectl.New("delete", "pod", "web"), "not a read-only command"},
		{"session flag", kubectl.New("get", "pods", "--token=x"), "the command sets --token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// false would add an exit error had the command run.
			r := call(t, func(tb testing.TB) { newGate(t, tb, "false").Run(tb, tt.cmd) })
			if !strings.Contains(r.fatal, tt.want) || len(r.errs) > 0 {
				t.Errorf("fatal %q, errors %q; want only a fatal with %q", r.fatal, r.errs, tt.want)
			}
		})
	}
}

func TestGateRunFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prog    string
		want    string
		wantErr string
	}{
		// ls takes --kubeconfig, the first word the gate passes, for an
		// option it does not know.
		{name: "documented failure", prog: "ls", want: "unrecognized option"},
		{name: "other failure", prog: "ls", want: "waiting to start", wantErr: `want a failure with "waiting to start"`},
		{name: "exit 0", prog: "true", want: "waiting to start", wantErr: "exited 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := call(t, func(tb testing.TB) {
				newGate(t, tb, tt.prog).RunFails(tb, kubectl.New("logs", "web"), tt.want)
			})
			got := strings.Join(r.errs, "\n")
			if tt.wantErr == "" && got != "" || !strings.Contains(got, tt.wantErr) {
				t.Errorf("errors %q, want %q", got, tt.wantErr)
			}
		})
	}
}

func TestGateSkip(t *testing.T) {
	t.Parallel()

	r := call(t, func(tb testing.TB) {
		newGate(t, tb, "false").Skip(tb, kubectl.New("port-forward", "-n", "demo", "svc/web", "8080:80"), "binds a local port")
	})
	if len(r.errs) > 0 || r.fatal != "" {
		t.Fatalf("errors %q, fatal %q", r.errs, r.fatal)
	}
	if !strings.Contains(r.skipped, "port-forward") || !strings.Contains(r.skipped, "binds a local port") {
		t.Errorf("skipped %q", r.skipped)
	}
	r = call(t, func(tb testing.TB) { newGate(t, tb, "false").Skip(tb, kubectl.Cmd{}, "nothing") })
	if r.fatal == "" {
		t.Error("a zero command skipped without a fatal")
	}
}

func TestNewGateWantsAPinnedKubeconfig(t *testing.T) {
	t.Parallel()

	r := call(t, func(tb testing.TB) {
		kubectltest.NewGate(tb, kubectltest.Config{Session: kubectl.Session{Context: "default", CurrentContext: "default"}})
	})
	if !strings.Contains(r.fatal, "pin its kubeconfig") {
		t.Errorf("fatal %q", r.fatal)
	}
}

func TestPinnedSession(t *testing.T) {
	t.Parallel()

	got := kubectl.Decorate(kubectl.New("get", "pods"), kubectltest.PinnedSession("/k/config", "dev")).Argv()
	want := []string{"kubectl", "--kubeconfig", "/k/config", "--context", "dev", "get", "pods"}
	if !slices.Equal(got, want) {
		t.Errorf("argv %q, want %q", got, want)
	}
}

func TestClusterKubeconfig(t *testing.T) {
	t.Setenv(kubectltest.EnvKubeconfig, "rel/config")
	want, err := filepath.Abs("rel/config")
	if err != nil {
		t.Fatal(err)
	}
	if got := kubectltest.ClusterKubeconfig(t); got != want {
		t.Errorf("ClusterKubeconfig = %q, want %q", got, want)
	}
	t.Setenv(kubectltest.EnvKubeconfig, "")
	r := call(t, func(tb testing.TB) { kubectltest.ClusterKubeconfig(tb) })
	if !strings.Contains(r.fatal, "make test-cluster") {
		t.Errorf("fatal %q", r.fatal)
	}
}

func TestShown(t *testing.T) {
	t.Parallel()

	var s kubectltest.Shown
	r := call(t, func(tb testing.TB) {
		s.Add(tb, "pods", kubectl.New("get", "pods", "-A"))
		s.Add(tb, "dashboard", kubectl.New("get", "pods", "-A"))
		s.AddSkip(tb, "forwards", kubectl.New("port-forward", "pod/web", "8080:80"), "binds a port")
		s.AddFailing(tb, "picker", kubectl.New("logs", "-f", "web", "-c", "app"), "waiting to start")
		s.Add(tb, "broken", kubectl.Cmd{})
	})
	if len(r.errs) != 1 || !strings.Contains(r.errs[0], "broken shows no command") {
		t.Errorf("errors %q, want one for the zero command", r.errs)
	}
	items := s.Items()
	if s.Len() != 3 || len(items) != 3 {
		t.Fatalf("%d items, want 3: %+v", len(items), items)
	}
	if got := items[0].Sources; !slices.Equal(got, []string{"pods", "dashboard"}) {
		t.Errorf("sources %q", got)
	}
	if items[1].Skip != "binds a port" || items[2].Fails != "waiting to start" {
		t.Errorf("items %+v", items)
	}
}

func TestRunAll(t *testing.T) {
	t.Parallel()

	var s kubectltest.Shown
	s.Add(t, "pods", kubectl.New("get", "pods", "-A"))
	s.Add(t, "events", kubectl.New("events", "-A"))
	s.AddSkip(t, "forwards", kubectl.New("port-forward", "pod/web", "8080:80"), "binds a port")
	newGate(t, t, "true").RunAll(t, &s)
}
