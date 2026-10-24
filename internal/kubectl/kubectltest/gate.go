package kubectltest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
)

const (
	// EnvKubeconfig names the kubeconfig of the cluster the gate runs
	// against. Packages whose TestMain points KUBECONFIG at a fake read
	// the cluster from here.
	EnvKubeconfig = "K4S_CLUSTER_KUBECONFIG"
	// StreamTimeout is how long a streaming command (Streams) runs before
	// the gate stops it and counts it as a success.
	StreamTimeout = 3 * time.Second
	// RunTimeout bounds every other command.
	RunTimeout = 30 * time.Second
	// maxRunning bounds the kubectl processes one Gate runs at once.
	maxRunning = 4
)

// Documented failures: exact commands that kubectl itself refuses in a
// cluster state k4s shows without an error, with the stderr that says so.
const (
	// FailNoPodMetrics: `kubectl top pods` exits 1 when no pod in the
	// scope reports metrics and one is older than two minutes, such as a
	// namespace of crash-looping pods; k4s shows an empty table.
	FailNoPodMetrics = "Metrics not available for pod"
	// FailWaitingToStart: `kubectl logs` exits 1 for a container that has
	// never started, such as an app container behind a failing init
	// container; k4s's logs view waits for it.
	FailWaitingToStart = "is waiting to start"
)

// ClusterKubeconfig returns the absolute path EnvKubeconfig names, and
// fails t when it is not set: under the cluster build tag a missing
// cluster is an error, never a pass.
func ClusterKubeconfig(t testing.TB) string {
	t.Helper()
	path := os.Getenv(EnvKubeconfig)
	if path == "" {
		t.Fatalf("%s is not set: run make test-cluster against make demo", EnvKubeconfig)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("resolve %s: %v", EnvKubeconfig, err)
	}
	return abs
}

// PinnedSession is the session of `k4s --kubeconfig <file> --context
// <name>`: every command it decorates names both, so kubectl reads that
// file and nothing else.
func PinnedSession(kubeconfig, context string) kubectl.Session {
	return kubectl.Session{
		Context:        context,
		CurrentContext: context,
		ContextFlag:    true,
		Kubeconfig:     []string{kubeconfig},
		KubeconfigFlag: true,
	}
}

// Config configures a Gate.
type Config struct {
	// Session decorates every command as the root decorates the footer's;
	// it must pin the kubeconfig (see PinnedSession).
	Session kubectl.Session
	// StreamTimeout overrides StreamTimeout; zero keeps it.
	StreamTimeout time.Duration
	// LookPath resolves kubectl; nil means exec.LookPath.
	LookPath func(file string) (string, error)
}

// Gate runs the commands k4s shows against a cluster: decorated for its
// session, checked to paste as their argv and to only read, then run as
// argv through kubectl.Runner, never a shell. kubectl gets PATH and a
// throwaway HOME, so no kubeconfig or cache of the developer's is read.
type Gate struct {
	session kubectl.Session
	runner  *kubectl.Runner
	stream  time.Duration
	slots   chan struct{}
}

// NewGate returns a Gate for cfg; it fails t when cfg.Session lets
// kubectl pick its own kubeconfig.
func NewGate(t testing.TB, cfg Config) *Gate {
	t.Helper()
	argv := kubectl.Decorate(kubectl.New("version"), cfg.Session).Argv()
	if !slices.Contains(argv, "--kubeconfig") {
		t.Fatalf("the gate's session must pin its kubeconfig, got %q", argv)
	}
	home := t.TempDir()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	stream := cfg.StreamTimeout
	if stream <= 0 {
		stream = StreamTimeout
	}
	return &Gate{
		session: cfg.Session,
		runner: kubectl.NewRunner(kubectl.RunnerConfig{
			Timeout:  RunTimeout,
			LookPath: cfg.LookPath,
			Environ:  func() []string { return slices.Clone(env) },
		}),
		stream: stream,
		slots:  make(chan struct{}, maxRunning),
	}
}

// Session is the session the gate decorates with.
func (g *Gate) Session() kubectl.Session { return g.session }

// Run checks c and runs it, failing t unless it exits 0 or, for a command
// that Streams, is still running after the stream timeout. It never runs
// a command that is not read-only. The result is kubectl's output.
func (g *Gate) Run(t testing.TB, c kubectl.Cmd) kubectl.Result {
	t.Helper()
	d := g.prepare(t, c)
	res, err := g.run(d, Streams(c))
	g.judge(t, d, err)
	return res
}

// RunObject is Run for a command about one object. When kubectl answers
// NotFound and exists then reports the object gone, the cluster deleted
// it (a CronJob's pod, an event that outlived its object): t is skipped,
// not failed.
func (g *Gate) RunObject(t testing.TB, c kubectl.Cmd, exists func() bool) {
	t.Helper()
	d := g.prepare(t, c)
	_, err := g.run(d, Streams(c))
	if gone(err, exists) {
		t.Skipf("not run to the end: %s: %v, and the object is gone", d.String(), err)
	}
	g.judge(t, d, err)
}

// notFound is how kubectl's stderr names a missing object.
const notFound = "(NotFound)"

// gone reports a NotFound from kubectl for an object that exists, when
// given, then reports gone.
func gone(err error, exists func() bool) bool {
	var exit *kubectl.ExitError
	return exists != nil && errors.As(err, &exit) && strings.Contains(exit.Stderr, notFound) && !exists()
}

// judge fails t unless err is nil or the timeout that stops a stream.
func (g *Gate) judge(t testing.TB, d kubectl.Cmd, err error) {
	t.Helper()
	switch {
	case err == nil:
	case Streams(d) && errors.Is(err, context.DeadlineExceeded):
		t.Logf("%s: still streaming after %s, which counts as success", d.String(), g.stream)
	default:
		t.Errorf("%s: %v", d.String(), err)
	}
}

// RunFails checks and runs c like Run, for a command with a documented
// failure: it fails t unless kubectl exits non-zero with want in its
// stderr, or runs as Run would have it. Running passes too, since the
// state behind the failure (no pod reporting metrics yet, a container not
// started yet) can change while the gate runs. kubectl may write a
// notice first ("Defaulted container ..."), so all of stderr counts.
func (g *Gate) RunFails(t testing.TB, c kubectl.Cmd, want string) {
	t.Helper()
	g.runFails(t, c, want, nil)
}

// runFails is RunFails that, given exists, skips t as RunObject does when
// the object is gone.
func (g *Gate) runFails(t testing.TB, c kubectl.Cmd, want string, exists func() bool) {
	t.Helper()
	d := g.prepare(t, c)
	res, err := g.run(d, Streams(c))
	var exit *kubectl.ExitError
	switch {
	case err == nil, Streams(c) && errors.Is(err, context.DeadlineExceeded):
		t.Logf("%s: ran; the documented failure (%q) did not happen this time", d.String(), want)
	case errors.As(err, &exit) && strings.Contains(string(res.Stderr), want):
		t.Logf("%s: fails as documented: %s", d.String(), exit.Stderr)
	case gone(err, exists):
		t.Skipf("not run to the end: %s: %v, and the object is gone", d.String(), err)
	default:
		t.Errorf("%s: %v, want a failure with %q", d.String(), err, want)
	}
}

// Skip records c as shown but deliberately not run, with why, after
// checking that its footer pastes as its argv. It ends the test with
// t.Skip, so call it from the command's own subtest.
func (g *Gate) Skip(t testing.TB, c kubectl.Cmd, why string) {
	t.Helper()
	if c.IsZero() {
		t.Fatal("no command: a builder refused it")
	}
	d := kubectl.Decorate(c, g.session)
	if err := CheckFooter(d); err != nil {
		t.Error(err)
	}
	t.Skipf("not run: %s: %s", d.Display(), why)
}

// prepare refuses a zero or writing command and returns c decorated for
// the session, failing t when that footer does not paste as its argv.
func (g *Gate) prepare(t testing.TB, c kubectl.Cmd) kubectl.Cmd {
	t.Helper()
	if err := CheckReadOnly(c); err != nil {
		t.Fatalf("refusing to run %q: %v", c.String(), err)
	}
	d := kubectl.Decorate(c, g.session)
	if err := CheckFooter(d); err != nil {
		t.Error(err)
	}
	return d
}

func (g *Gate) run(d kubectl.Cmd, streams bool) (kubectl.Result, error) {
	g.slots <- struct{}{}
	defer func() { <-g.slots }()
	timeout := RunTimeout
	if streams {
		timeout = g.stream
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return g.runner.Run(ctx, d)
}
