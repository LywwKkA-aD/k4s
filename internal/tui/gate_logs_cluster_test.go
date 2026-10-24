//go:build cluster

package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/kubectl/kubectltest"
	"github.com/LywwKkA-aD/k4s/internal/tui/tuitest"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// The logs footers: the container picker previews each container's logs
// (or exec), the tail prompt the logs at the count typed, and the logs
// view the stream it shows, --previous included. A logs command is about
// pods, so a pod the cluster deleted meanwhile skips it.

// addPicker adds the picker's footer on each container, then follows the
// pick of each to the prompt or exec it leads to.
func (r gateRig) addPicker(t *testing.T, shown *kubectltest.Shown, sets *[]podSet, source string, req views.ContainerPromptRequestMsg) {
	t.Helper()
	m := gateUpdate(r.root(), req)
	if m.overlay == nil {
		t.Errorf("%s: no container picker for %+v", source, req)
		return
	}
	for _, c := range req.Containers {
		at := source + " picker on " + c
		if req.NextKind == "exec" {
			shown.AddSkip(t, at, m.activeCommand(), "kubectl exec -it hands the terminal to a shell in the container")
		} else {
			r.addLogsCmd(t, shown, at, m.activeCommand(), req.Namespace, req.Pods)
		}
		for _, next := range r.pick(t, m) {
			r.addRequest(t, shown, sets, at+" enter", next)
		}
		m = gateKeys(m, "down")
	}
}

// addTail adds the tail prompt's footer at its default count, then the
// logs view Enter opens.
func (r gateRig) addTail(t *testing.T, shown *kubectltest.Shown, sets *[]podSet, source string, req views.TailPromptRequestMsg) {
	t.Helper()
	m := gateUpdate(r.root(), req)
	if m.overlay == nil {
		t.Errorf("%s: no tail prompt for %+v", source, req)
		return
	}
	r.addLogsCmd(t, shown, source+" tail prompt", m.activeCommand(), req.Namespace, req.Pods)
	for _, next := range r.pick(t, m) {
		r.addRequest(t, shown, sets, source+" tail prompt enter", next)
	}
}

// pick presses Enter on the open overlay and returns the request its
// answer becomes, one hop of the program loop at a time.
func (r gateRig) pick(t *testing.T, m Model) []tea.Msg {
	t.Helper()
	m, answers := tuitest.Step(t, m, tuitest.Enter())
	var out []tea.Msg
	for _, a := range answers {
		_, next := tuitest.Step(t, m, a)
		out = append(out, next...)
	}
	return out
}

// addLogsView adds the logs view's footer for req and, for one pod whose
// container restarted, the footer of its previous instance (p). A
// deployment's or service's stream adds the pod-set check of its selector.
func (r gateRig) addLogsView(t *testing.T, shown *kubectltest.Shown, sets *[]podSet, source string, req views.LogsRequestMsg) {
	t.Helper()
	c := gateUpdate(r.root(), req).activeCommand()
	r.addLogsCmd(t, shown, source+" logs view", c, req.Namespace, req.Pods)
	if slices.Contains(c.Args, "-l") {
		*sets = append(*sets, podSet{source: source, footer: c, target: req.Logs})
	}
	if len(req.Pods) != 1 || req.Previous || !r.restarted(t, req.Namespace, req.Pods[0], req.Container) {
		return
	}
	prev := req
	prev.Previous = true
	r.addLogsCmd(t, shown, source+" logs view p", gateUpdate(r.root(), prev).activeCommand(), req.Namespace, req.Pods)
}

// addLogsCmd adds c, a logs command for pods in ns. Following a container
// that never started is a documented failure: kubectl refuses it while
// k4s waits for the container.
func (r gateRig) addLogsCmd(t *testing.T, shown *kubectltest.Shown, source string, c kubectl.Cmd, ns string, podNames []string) {
	t.Helper()
	switch {
	case slices.Contains(c.Args, "-l") || len(podNames) != 1:
		shown.Add(t, source, c)
	case r.neverStarted(t, ns, podNames[0], flagValue(c.Args, "-c")):
		shown.AddFailing(t, source, c, kubectltest.FailWaitingToStart)
	default:
		shown.AddObject(t, source, c, r.exists(views.ResourceRef{Kind: "pod", Namespace: ns, Name: podNames[0]}))
	}
}

// pod reads one pod; nil when it is gone.
func (r gateRig) pod(t *testing.T, ns, name string) *corev1.Pod {
	t.Helper()
	p, err := r.client.Clientset.CoreV1().Pods(ns).Get(r.ctx(t), name, metav1.GetOptions{})
	if err != nil {
		t.Logf("pod %s/%s: %v", ns, name, err)
		return nil
	}
	return p
}

// containerStatus is the status of container in p, kubectl's default
// container when it is empty.
func containerStatus(p *corev1.Pod, container string) (corev1.ContainerStatus, bool) {
	if container == "" {
		container = p.Annotations["kubectl.kubernetes.io/default-container"]
	}
	if container == "" && len(p.Spec.Containers) > 0 {
		container = p.Spec.Containers[0].Name
	}
	for _, s := range slices.Concat(p.Status.ContainerStatuses, p.Status.InitContainerStatuses) {
		if s.Name == container {
			return s, true
		}
	}
	return corev1.ContainerStatus{}, false
}

// neverStarted reports a container that is waiting and has never run.
func (r gateRig) neverStarted(t *testing.T, ns, pod, container string) bool {
	t.Helper()
	p := r.pod(t, ns, pod)
	if p == nil {
		return false
	}
	s, ok := containerStatus(p, container)
	return !ok || (s.State.Waiting != nil && s.RestartCount == 0 && s.LastTerminationState.Terminated == nil)
}

// restarted reports a container with a previous instance to read.
func (r gateRig) restarted(t *testing.T, ns, pod, container string) bool {
	t.Helper()
	p := r.pod(t, ns, pod)
	if p == nil {
		return false
	}
	s, ok := containerStatus(p, container)
	return ok && s.RestartCount > 0
}

// podSet is a multi-pod logs footer and the pods k4s resolved for it.
type podSet struct {
	source string
	footer kubectl.Cmd
	target k8s.LogTarget
}

// checkPodSets runs `kubectl get pods -l '<selector from the footer>' -o
// name` for every multi-pod logs footer and holds it to the set k4s
// resolved: the pods it streams and the finished ones the selector still
// matches.
func (r gateRig) checkPodSets(t *testing.T, sets []podSet) {
	t.Helper()
	seen := map[string]bool{}
	for _, s := range sets {
		key := s.footer.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		t.Run("pod set of "+s.footer.Display(), func(t *testing.T) {
			t.Parallel()
			t.Logf("shown by %s", s.source)
			r.checkPodSet(t, s)
		})
	}
	t.Logf("%d pod sets to check", len(seen))
}

// checkPodSet compares once more on a mismatch, against the pods resolved
// again: pods may come and go between the resolve and the list.
func (r gateRig) checkPodSet(t *testing.T, s podSet) {
	t.Helper()
	sel, ns := flagValue(s.footer.Args, "-l"), flagValue(s.footer.Args, "-n")
	got, want := r.matched(t, sel, ns), resolvedSet(s.target)
	if slices.Equal(got, want) {
		return
	}
	again, err := r.client.ResolveLogTarget(r.ctx(t), s.target.Kind, ns, s.target.Name)
	if err != nil {
		t.Fatalf("resolve %s %s/%s again: %v", s.target.Kind, ns, s.target.Name, err)
	}
	if now := flagValue(views.LogsCommand(ns, again.PodNames(), "", 1, again).Args, "-l"); now != sel {
		t.Skipf("the footer's selector went from %q to %q while the gate ran", sel, now)
	}
	if got, want = r.matched(t, sel, ns), resolvedSet(again); !slices.Equal(got, want) {
		t.Errorf("kubectl matches %q, k4s resolved %q", got, want)
	}
}

// matched is the pods `kubectl get pods -l <sel> -n <ns>` names, sorted.
func (r gateRig) matched(t *testing.T, sel, ns string) []string {
	t.Helper()
	res := r.gate.Run(t, kubectl.New("get", "pods", "-l", sel, "-n", ns, "-o", "name"))
	var out []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(res.Stdout)), "\n") {
		if name, ok := strings.CutPrefix(line, "pod/"); ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// resolvedSet is the pods target's shown selector matches by k4s's
// account: those it streams and the skipped ones still in the selector,
// sorted.
func resolvedSet(target k8s.LogTarget) []string {
	out := target.PodNames()
	for _, sk := range target.Skipped {
		if sk.InSelector {
			out = append(out, sk.Name)
		}
	}
	slices.Sort(out)
	return out
}
