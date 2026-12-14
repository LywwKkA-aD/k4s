package kubectltest_test

import (
	"fmt"
	"os"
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

// scripts stand in for kubectl where the gate's handling of a failure or
// a stream depends on what the program prints. System programs differ:
// uutils' yes and ls refuse --kubeconfig, which GNU yes prints forever.
var scripts = map[string]string{
	"yes": "while :; do echo y; done",
	"ls":  `echo "ls: unrecognized option '$1'" >&2; exit 2`,
}

// program stands kubectl in for a system program, or a script for one,
// so the gate's handling of exits, failures and streams is tested without
// a cluster.
func program(t *testing.T, name string) func(string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX programs only")
	}
	if body, ok := scripts[name]; ok {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // the stand-in must be executable
			t.Fatalf("write %s: %v", name, err)
		}
		return func(string) (string, error) { return path, nil }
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
		follow  bool
		want    string
		wantErr string
		wantLog string
	}{
		// The ls script refuses --kubeconfig, the first word the gate
		// passes, as an option it does not know.
		{name: "documented failure", prog: "ls", want: "unrecognized option"},
		{name: "other failure", prog: "ls", want: "waiting to start", wantErr: `want a failure with "waiting to start"`},
		{name: "the state changed and it ran", prog: "true", want: "waiting to start", wantLog: "did not happen this time"},
		{name: "the container started and streams", prog: "yes", follow: true, want: "waiting to start", wantLog: "did not happen this time"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := kubectl.New("logs", "web")
			if tt.follow {
				cmd = kubectl.New("logs", "-f", "web")
			}
			r := call(t, func(tb testing.TB) { newGate(t, tb, tt.prog).RunFails(tb, cmd, tt.want) })
			got := strings.Join(r.errs, "\n")
			if tt.wantErr == "" && got != "" || !strings.Contains(got, tt.wantErr) {
				t.Errorf("errors %q, want %q", got, tt.wantErr)
			}
			if logs := strings.Join(r.logs, "\n"); !strings.Contains(logs, tt.wantLog) {
				t.Errorf("logs %q, want %q", logs, tt.wantLog)
			}
		})
	}
}

func TestGateRunObject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		object      string
		exists      bool
		wantSkip    bool
		wantErr     string
		wantChecked bool
	}{
		{name: "found", object: "web", exists: true},
		{name: "gone since it was listed", object: "gone", exists: false, wantSkip: true, wantChecked: true},
		{name: "not found but still there", object: "gone", exists: true, wantErr: "NotFound", wantChecked: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checked := false
			exists := func() bool { checked = true; return tt.exists }
			r := call(t, func(tb testing.TB) {
				g := kubectltest.NewGate(tb, kubectltest.Config{
					Session:  kubectltest.PinnedSession("/clusters/demo", "default"),
					LookPath: self(t),
				})
				g.RunObject(tb, kubectl.New("describe", "pod", tt.object, "-n", "demo"), exists)
			})
			if got := r.skipped != ""; got != tt.wantSkip {
				t.Errorf("skipped %q, want skip %v", r.skipped, tt.wantSkip)
			}
			if got := strings.Join(r.errs, "\n"); !strings.Contains(got, tt.wantErr) || (tt.wantErr == "" && got != "") {
				t.Errorf("errors %q, want %q", got, tt.wantErr)
			}
			if checked != tt.wantChecked {
				t.Errorf("exists checked %v, want %v", checked, tt.wantChecked)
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

// TestShownMerges: a command shown by several sources keeps what any of
// them knows about it, and one source running what another skips is an
// error.
func TestShownMerges(t *testing.T) {
	t.Parallel()

	var s kubectltest.Shown
	logs := kubectl.New("logs", "-f", "web", "-c", "app")
	exec := kubectl.New("exec", "-it", "web", "--", "sh")
	r := call(t, func(tb testing.TB) {
		s.Add(tb, "tail prompt", logs)
		s.AddObject(tb, "logs view", logs, func() bool { return false })
		s.AddFailing(tb, "picker", logs, kubectltest.FailWaitingToStart)
		s.AddSkip(tb, "picker", exec, "interactive")
		s.Add(tb, "somewhere", exec)
	})
	if len(r.errs) != 1 || !strings.Contains(r.errs[0], "skips it") {
		t.Errorf("errors %q, want one for the skip conflict", r.errs)
	}
	it := s.Items()[0]
	if it.Exists == nil || it.Exists() || it.Fails != kubectltest.FailWaitingToStart || len(it.Sources) != 3 {
		t.Errorf("merged item %+v", it)
	}
}

// TestRunAllGoneWithADocumentedFailure: a command with a documented
// failure about an object the cluster deleted is skipped, not failed.
func TestRunAllGoneWithADocumentedFailure(t *testing.T) {
	t.Parallel()

	var s kubectltest.Shown
	cmd := kubectl.New("logs", "gone", "-c", "app")
	s.AddObject(t, "logs view", cmd, func() bool { return false })
	s.AddFailing(t, "picker", cmd, kubectltest.FailWaitingToStart)
	g := kubectltest.NewGate(t, kubectltest.Config{Session: kubectltest.PinnedSession("/clusters/demo", "default"), LookPath: self(t)})
	g.RunAll(t, &s)
}

func TestRunAll(t *testing.T) {
	t.Parallel()

	var s kubectltest.Shown
	s.Add(t, "pods", kubectl.New("get", "pods", "-A"))
	s.Add(t, "events", kubectl.New("events", "-A"))
	s.AddObject(t, "pods", kubectl.New("describe", "pod", "web"), func() bool { return true })
	s.AddSkip(t, "forwards", kubectl.New("port-forward", "pod/web", "8080:80"), "binds a port")
	newGate(t, t, "true").RunAll(t, &s)
}
