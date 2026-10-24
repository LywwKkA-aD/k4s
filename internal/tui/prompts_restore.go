package tui

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/forwards"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/overlay"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// forwardsNotice is the status for what mgr had to say about loading the
// saved forwards, such as a corrupt file set aside; "" when there is
// nothing to say. The Manager says it once, so the forwards view, which
// asks too, does not repeat it. The text quotes the file's parse error.
func forwardsNotice(mgr *forwards.Manager) string {
	if mgr == nil {
		return ""
	}
	n := mgr.TakeNotice()
	if n == "" {
		return ""
	}
	return "forwards: " + sanitize.Line(n)
}

// onRestoreDecision acts on the startup question about saved forwards.
// Reviving says so at once, and again how it went once every revival has
// answered.
//
// "Revive" is best-effort: each Start call goes through the usual
// port-availability pre-check, so entries whose local port is now
// occupied (or privileged) end up in Error status and the user can
// retry from the forwards view.
func (m Model) onRestoreDecision(msg overlay.RestoreDecisionMsg) (Model, tea.Cmd) {
	if !msg.Revive {
		return m, nil
	}
	if m.forwardsStopping() {
		return m.setError(msgForwardsStopping)
	}
	revive, n := m.reviveAll()
	if revive == nil {
		return m, nil
	}
	m, said := m.setStatus(status.Info, "reviving "+forwardCount(n)+"…")
	return m, tea.Batch(said, revive)
}

// reviveAll is the Cmd that Revives every forward the restore question
// offered, together, each bounded like a start, and says how it went, and
// how many it revives. The Manager's change channel refreshes the
// forwards view. A forward saved before k4s recorded servers is saved for
// this cluster as it starts: answering the question confirmed it.
func (m Model) reviveAll() (tea.Cmd, int) {
	if m.forwardMgr == nil {
		return nil, 0
	}
	mgr := m.forwardMgr
	offered := restorable(mgr, currentContextName(m.client))
	if len(offered) == 0 {
		return nil, 0
	}
	return func() tea.Msg { return reviveReport(mgr.Revive, offered) }, len(offered)
}

// reviveReport revives each of offered at once and says how it went: how
// many came back, and the first failure with the forward it hit.
func reviveReport(revive func(context.Context, string) error, offered []forwards.Active) views.StatusMsg {
	errs := make([]error, len(offered))
	var wg sync.WaitGroup
	for i, a := range offered {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), forwardStartTimeout)
			defer cancel()
			errs[i] = revive(ctx, a.Forward.ID)
		})
	}
	wg.Wait()
	failed := slices.IndexFunc(errs, func(err error) bool { return err != nil })
	if failed < 0 {
		shows := "them"
		if len(offered) == 1 {
			shows = "it"
		}
		return views.StatusMsg{Level: status.OK, Text: "revived " + forwardCount(len(offered)) + " · :pf shows " + shows}
	}
	revived := len(offered) - countErrs(errs)
	text := fmt.Sprintf("port-forward: revived %d of %s · %s: %s",
		revived, forwardCount(len(offered)), forwardLabel(offered[failed].Forward), errs[failed].Error())
	return views.StatusMsg{Level: status.Error, Text: sanitize.Line(text)}
}

func countErrs(errs []error) int {
	n := 0
	for _, err := range errs {
		if err != nil {
			n++
		}
	}
	return n
}

// forwardCount is "1 forward" or "N forwards".
func forwardCount(n int) string {
	if n == 1 {
		return "1 forward"
	}
	return fmt.Sprintf("%d forwards", n)
}

// forwardLabel names a saved forward for the restore question and its
// report: "pod/web · demo · 8080 → 80", as the forwards view lists it.
func forwardLabel(f forwards.Forward) string {
	return fmt.Sprintf("%s/%s · %s · %d → %d", f.Kind, f.Name, f.Namespace, f.LocalPort, f.RemotePort)
}

// restoreOverlay asks whether to revive the forwards saved for this
// cluster, naming them and the clusters they were saved for; nil when
// there are none to offer. What it names is what reviveAll starts. A
// forward saved without a context, for a client that knows no server,
// names no cluster.
func restoreOverlay(mgr *forwards.Manager, ctx string, now func() time.Time) overlay.Overlay {
	if mgr == nil {
		return nil
	}
	offered := restorable(mgr, ctx)
	if len(offered) == 0 {
		return nil
	}
	clusters := make([]string, 0, 2)
	labels := make([]string, 0, len(offered))
	for _, a := range offered {
		labels = append(labels, forwardLabel(a.Forward))
		if w := a.Where(); w != "" && !slices.Contains(clusters, w) {
			clusters = append(clusters, w)
		}
	}
	return overlay.NewRestore(labels, now, clusters...)
}

// restorable is what the restore question offers: the forwards the Manager
// lists for its cluster, saved under the context ctx or under none.
func restorable(mgr *forwards.Manager, ctx string) []forwards.Active {
	list := mgr.List()
	out := make([]forwards.Active, 0, len(list))
	for _, a := range list {
		if a.Forward.Context == "" || a.Forward.Context == ctx {
			out = append(out, a)
		}
	}
	return out
}
