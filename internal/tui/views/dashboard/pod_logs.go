package dashboard

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/async"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// l on a pod row that names no container (panel 7's top pods, a pod the
// typed lookup has not reached) looks the pod up first, as :pods does: a
// pod of several containers opens the container picker, where kubectl
// logs without -c would stop at "a container name must be specified". It
// shares the deployment resolve's in-flight slot, so the last l wins.

// startPodLogs looks up the containers of pod k. A repeat l on the pod
// being looked up starts nothing.
func (m Model) startPodLogs(k dash.ObjectKey) (views.View, tea.Cmd) {
	tok := m.tok.Next()
	acts, ok := m.acts.Supersede(actionLogs, k.String(), tok)
	if !ok {
		return m, nil
	}
	m.tok, m.acts, m.logsFor = tok, acts, k
	c := m.client
	lookup := async.Run(tok, async.DefaultTimeout, func(ctx context.Context) (k8s.Containers, error) {
		return c.PodContainers(ctx, k.Namespace, k.Name)
	})
	slow := m.clock.Tick(resolvingDelay, func(time.Time) tea.Msg { return logsResolvingMsg{tok: tok} })
	return m, tea.Batch(lookup, slow)
}

// onPodLogs takes the reply of the lookup in flight and asks the root for
// the prompt it leads to, marked Detached when the cursor has left the
// row, or says why there is nothing to stream.
func (m Model) onPodLogs(msg async.Result[k8s.Containers]) (views.View, tea.Cmd) {
	acts, ok := m.acts.End(actionLogs, msg.Token)
	if !ok {
		return m, nil
	}
	m.acts = acts
	f := m.mem.focus
	r, on := f.selected(m.rows(f.panel))
	detached := !on || r.target != m.logsFor
	return m, podLogsRequest(m.logsFor, msg.Value, msg.Err, detached, m.session)
}

// podLogsRequest is the prompt request for pod k running cs, or the
// status that says why there is none, its can-i decorated for s.
func podLogsRequest(k dash.ObjectKey, cs k8s.Containers, err error, detached bool, s kubectl.Session) tea.Cmd {
	switch {
	case apierrors.IsNotFound(err):
		return statusCmd(status.Warn, goneObject(k))
	case err != nil:
		return statusCmd(status.Error, "logs of "+objectName(k)+": "+stale.Describe(err, s))
	}
	names := cs.Names()
	if len(names) == 0 {
		return statusCmd(status.Warn, objectName(k)+" has no containers")
	}
	ref := views.ResourceRef{Kind: "pod", Namespace: k.Namespace, Name: k.Name}
	pods := []string{k.Name}
	var req tea.Msg = views.TailPromptRequestMsg{
		Namespace: k.Namespace, Pods: pods, Container: names[0], Target: ref, Detached: detached,
	}
	if len(names) > 1 {
		req = views.ContainerPromptRequestMsg{
			Namespace: k.Namespace, Pods: pods, Containers: names, Init: cs.InitNames(), NextKind: "logs",
			Target: ref, Detached: detached,
		}
	}
	return func() tea.Msg { return req }
}
