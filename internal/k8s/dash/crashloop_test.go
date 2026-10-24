package dash

import (
	"slices"
	"testing"
	"time"
)

func loopPod(status string, ready, restarts int, last time.Duration) podRow {
	return podRow{
		name: "crash-loop", namespace: "k4s-broken", node: "k3s-cp-1", status: status,
		ready: ready, readyOf: 1, readyOK: true, restarts: restarts,
		lastRestart: fixedNow.Add(-last), created: fixedNow.Add(-24 * time.Hour),
	}
}

// TestACrashLoopStaysFlaggedWhileItRestarts: a crash-looping pod shows
// Running for a few seconds between back-offs. A pod k4s saw crash stays
// flagged as the crash it last saw until it has stayed up for
// restartSettle since its last restart; one k4s never saw crash (all the
// pods of a node that restarted) is only worth knowing.
func TestACrashLoopStaysFlaggedWhileItRestarts(t *testing.T) {
	t.Parallel()

	steps := []struct {
		name   string
		pod    podRow
		reason string // the failing reason it counts under; "" when not flagged
	}{
		{name: "backing off", pod: loopPod("CrashLoopBackOff", 0, 243, 30*sec), reason: "CrashLoopBackOff"},
		{name: "running between back-offs", pod: loopPod("Running", 1, 244, 5*time.Minute), reason: "CrashLoopBackOff"},
		{name: "terminated again", pod: loopPod("Error", 0, 244, 2*sec), reason: "Error"},
		{name: "running again", pod: loopPod("Running", 1, 245, 5*time.Minute), reason: "Error"},
		{name: "up past the settle time", pod: loopPod("Running", 1, 245, restartSettle+time.Minute)},
		{name: "restarted again, not seen crashing", pod: loopPod("Running", 1, 246, 10*sec)},
	}
	var st store
	for _, step := range steps {
		st.pods = []podRow{step.pod}
		st.crashing = crashMemory(st.crashing, st.pods, fixedNow)
		p := derivePods(st, Ledger{}, Scope{}, fixedNow)
		flagged := len(p.Problems) == 1 && p.Problems[0].Class == ClassCrash && p.Problems[0].Sev == SevFailing
		if flagged != (step.reason != "") {
			t.Fatalf("%s: problems %+v, want flagged %v", step.name, p.Problems, step.reason != "")
		}
		if step.reason == "" {
			if len(p.Restarted) != 1 || p.Restarted[0].Sev != SevInfo {
				t.Fatalf("%s: restarted %+v, want the pod as worth knowing", step.name, p.Restarted)
			}
			continue
		}
		if got := p.Problems[0].Status; got != step.pod.status {
			t.Fatalf("%s: status %q, want what kubectl shows, %q", step.name, got, step.pod.status)
		}
		if got := p.Problems[0].Reason; got != step.reason {
			t.Fatalf("%s: reason %q, want %q", step.name, got, step.reason)
		}
		if want := []ReasonCount{{Reason: step.reason, Count: 1}}; !slices.Equal(p.Failing, want) {
			t.Fatalf("%s: failing %v, want %v", step.name, p.Failing, want)
		}
		if len(p.Restarted) != 0 {
			t.Fatalf("%s: a flagged pod is also listed as restarted", step.name)
		}
	}
}

// TestAnInitCrashLoopStaysFlagged: an init container that crash loops
// walks Init:CrashLoopBackOff, Init:1/2 while it runs again, and
// Init:Error; it stays the crash k4s saw throughout.
func TestAnInitCrashLoopStaysFlagged(t *testing.T) {
	t.Parallel()

	var st store
	for _, step := range []struct {
		pod    podRow
		reason string
	}{
		{pod: loopPod("Init:CrashLoopBackOff", 0, 146, 30*sec), reason: "Init:CrashLoopBackOff"},
		{pod: loopPod("Init:1/2", 0, 147, 5*time.Minute), reason: "Init:CrashLoopBackOff"},
		{pod: loopPod("Init:Error", 0, 147, sec), reason: "Init:Error"},
	} {
		st.pods = []podRow{step.pod}
		st.crashing = crashMemory(st.crashing, st.pods, fixedNow)
		p := derivePods(st, Ledger{}, Scope{}, fixedNow)
		if len(p.Problems) != 1 || p.Problems[0].Sev != SevFailing || p.Problems[0].Reason != step.reason {
			t.Fatalf("%s: problems %+v, want failing as %s", step.pod.status, p.Problems, step.reason)
		}
		if p.Waiting() != 0 {
			t.Fatalf("%s: counted as not ready", step.pod.status)
		}
	}
}

// TestCrashMemoryForgetsWhatLeft: the memory holds only pods of the last
// list that are crashing or still settling, so it never grows.
func TestCrashMemoryForgetsWhatLeft(t *testing.T) {
	t.Parallel()

	other := loopPod("CrashLoopBackOff", 0, 3, sec)
	other.name = "other"
	mem := crashMemory(nil, []podRow{loopPod("CrashLoopBackOff", 0, 9, sec), other}, fixedNow)
	if len(mem) != 2 {
		t.Fatalf("memory = %v, want both crashing pods", mem)
	}
	mem = crashMemory(mem, []podRow{loopPod("Running", 1, 9, restartSettle+sec)}, fixedNow)
	if len(mem) != 0 {
		t.Fatalf("memory = %v, want nothing: one pod settled, the other left", mem)
	}
	if again := crashMemory(mem, []podRow{loopPod("Running", 1, 9, sec)}, fixedNow); len(again) != 0 {
		t.Fatalf("memory = %v: a running pod never seen crashing was remembered", again)
	}
}

// TestCrashMemorySkipsPodsItCannotTellApart: across all namespaces a
// Table row has no namespace, so two db-0 pods on one node look alike;
// one's crash must not stick to the other, so neither is remembered.
func TestCrashMemorySkipsPodsItCannotTellApart(t *testing.T) {
	t.Parallel()

	crashing := loopPod("CrashLoopBackOff", 0, 9, sec)
	crashing.name, crashing.namespace = "db-0", ""
	fine := loopPod("Running", 1, 2, time.Minute)
	fine.name, fine.namespace = "db-0", ""
	st := store{pods: []podRow{crashing, fine}}
	st.crashing = crashMemory(nil, st.pods, fixedNow)
	if len(st.crashing) != 0 {
		t.Fatalf("memory = %v, want nothing for pods it cannot tell apart", st.crashing)
	}
	p := derivePods(st, Ledger{}, Scope{}, fixedNow)
	if len(p.Problems) != 1 || p.Problems[0].Status != "CrashLoopBackOff" {
		t.Fatalf("problems = %+v, want only the crashing db-0", p.Problems)
	}
}
