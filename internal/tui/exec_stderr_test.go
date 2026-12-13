package tui

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// TestShellDoneSaysWhatKubectlSaid: a kubectl exec that fails says why on
// its stderr; the last line that says something lands in the status row,
// inert, instead of a bare exit status.
func TestShellDoneSaysWhatKubectlSaid(t *testing.T) {
	t.Parallel()

	req := views.ExecRequestMsg{Namespace: "k4s-demo", Pod: "heartbeat-1", Container: "heartbeat"}
	cases := []struct {
		name   string
		stderr string
		want   string
	}{
		{
			name:   "a completed pod",
			stderr: "error: cannot exec into a container in a completed pod; current phase is Succeeded\n",
			want:   "exec: cannot exec into a container in a completed pod; current phase is Succeeded",
		},
		{
			name:   "the last line wins, blank lines and CRs aside",
			stderr: "Unable to use a TTY - input is not a terminal\r\nerror: unable to upgrade connection: container not found (\"x\")\r\n\r\n  \n",
			want:   "exec: unable to upgrade connection: container not found (\"x\")",
		},
		{
			name:   "the session's own end",
			stderr: "command terminated with exit code 3\r\n",
			want:   "exec: command terminated with exit code 3",
		},
		{
			name:   "made inert",
			stderr: "error: \x1b]52;c;cm0gLXJmIH4=\x07boom\x1b[2J\n",
			want:   "exec: boom",
		},
		{
			// kubectl's notices say nothing about why it failed.
			name:   "notices are skipped",
			stderr: "Defaulted container \"app\" out of: app, proxy\nerror: unable to upgrade connection: Forbidden\nUnable to use a TTY - input is not a terminal or the right kind of file\n",
			want:   "exec: unable to upgrade connection: Forbidden",
		},
		{name: "only notices", stderr: "Defaulted container \"app\" out of: app, proxy\n", want: "exec: exit status 1"},
		{name: "nothing on stderr", stderr: "", want: "exec: exit status 1"},
		{name: "only blank lines", stderr: "\r\n \n", want: "exec: exit status 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			done := shellDoneMsg{req: req, shell: "sh", err: exitErr(t, "1"), stderr: tc.stderr, elapsed: time.Second}
			next, _ := newModel(nil, nil).Update(selfApplyingMsg(done))
			if msg, ok := next.(Model).status.Current(time.Now()); !ok || msg.Text != tc.want {
				t.Errorf("status = %q, %v; want %q", msg.Text, ok, tc.want)
			}
		})
	}
}

// TestShellRunWritesStderrOnTheTerminal: kubectl's own messages go to
// the terminal the shell draws on, not to k4s's stderr, which may be a
// file; the tail still keeps them for the status row.
func TestShellRunWritesStderrOnTheTerminal(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("POSIX shells only")
	}
	terminal, err := os.Create(filepath.Join(t.TempDir(), "tty"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = terminal.Close() })
	run := &shellRun{cmd: exec.Command("sh", "-c", "echo out; echo boom >&2; exit 3"), stderr: &tailWriter{}}
	var k4sStderr bytes.Buffer
	run.SetStdin(strings.NewReader(""))
	run.SetStdout(terminal)
	run.SetStderr(&k4sStderr)
	var exit *exec.ExitError
	if err := run.Run(); !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("Run = %v, want exit 3", err)
	}
	shown, err := os.ReadFile(terminal.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shown), "out\n") || !strings.Contains(string(shown), "boom\n") {
		t.Errorf("terminal shows %q, want both streams", shown)
	}
	if k4sStderr.Len() != 0 || run.stderr.String() != "boom\n" {
		t.Errorf("k4s stderr %q, tail %q", k4sStderr.String(), run.stderr.String())
	}
}

// TestExecFromTheRootRefusesAnEndedPod: a request the root looks up
// itself starts no shell in a pod that ran to completion.
func TestExecFromTheRootRefusesAnEndedPod(t *testing.T) {
	t.Parallel()

	c := tuitest.NewFakeClient(t, tuitest.WithObjects(tuitest.Namespace(tuitest.NamespaceDemo), completedPod("job-2")))
	m := withLookPath(newModel(c, nil), foundAt(fakeKubectlPath), nil)
	next, out := tuitest.Drive(t, m, views.ExecRequestMsg{Namespace: tuitest.NamespaceDemo, Pod: "job-2", Container: "app"})
	for _, msg := range out {
		if tuitest.IsExec(msg) {
			t.Fatal("a shell was started in a completed pod")
		}
	}
	want := "exec: demo/job-2: the pod has ended (Succeeded), no container runs"
	if msg, ok := next.status.Current(time.Now()); !ok || msg.Text != want {
		t.Errorf("status = %q, %v; want %q", msg.Text, ok, want)
	}
}
