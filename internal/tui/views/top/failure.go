package top

import (
	"errors"

	tea "charm.land/bubbletea/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/LywwKkA-aD/k4s/internal/cluster"
	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

const (
	metricsUnavailable = "metrics unavailable: "
	installMetrics     = "install metrics-server"
	// copyInstall stands in a status for the install command it is about,
	// which the footer shows and y copies.
	copyInstall = "y copies the kubectl apply command"
)

// report is the status for a failed fetch: once when the failure starts or
// changes, and for every fetch the user asked for, so a failing poll does
// not repeat itself every tick.
func (m Model) report(err error) tea.Cmd {
	if err == nil {
		return nil
	}
	if last := m.health.Err(); !m.asked && last != nil && last.Error() == err.Error() {
		return nil
	}
	return failureOf(err, m.distro, m.session).say
}

// failure is how a failed fetch reads: say is the status, about the
// kubectl command it names (a refusal's can-i, the install of
// metrics-server) so the root decorates it; body is the error body, with
// that command spelled out decorated for the session.
type failure struct {
	say  tea.Cmd
	body string
}

// failureOf words err on a cluster of distribution d for session s. RBAC
// refusing metrics is an error with its can-i; a metrics API that is
// absent or not ready, or any other failure, is a warning: the rest of k4s
// works without metrics. An absent one says what to do about it on d.
func failureOf(err error, d cluster.Distro, s kubectl.Session) failure {
	switch {
	case k8s.Classify(err).Kind == k8s.KindForbidden:
		return failure{say: stale.Say(status.Error, "", err), body: stale.Describe(err, s)}
	case !errors.Is(err, k8s.ErrMetricsUnavailable):
		return failure{say: stale.Say(status.Warn, metricsUnavailable, err), body: metricsUnavailable + stale.Describe(err, s)}
	case apierrors.IsServiceUnavailable(err):
		return plain(metricsUnavailable + "metrics-server is not ready (503)")
	}
	install := cluster.MetricsInstall(d)
	if install.IsZero() {
		return plain(metricsUnavailable + cluster.MetricsHint(d))
	}
	msg := views.StatusAboutMsg{
		StatusMsg: views.StatusMsg{Level: status.Warn, Text: metricsUnavailable + installMetrics + " · " + copyInstall},
		Cmd:       install,
	}
	return failure{
		say:  func() tea.Msg { return msg },
		body: metricsUnavailable + installMetrics + ": " + kubectl.Decorate(install, s).String(),
	}
}

// plain is a warning that names no command.
func plain(text string) failure {
	msg := views.StatusMsg{Level: status.Warn, Text: text}
	return failure{say: func() tea.Msg { return msg }, body: text}
}
