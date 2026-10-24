package describe

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
)

// failureText is how a failed describe reads in the body: what kubectl
// needs for a kind only it describes, the object gone, the server's
// refusal with its can-i decorated as the footer would, or the error.
func (m Model) failureText() string {
	var only kubectlOnlyError
	switch {
	case errors.As(m.err, &only):
		return only.Error()
	case m.gone(m.err):
		return m.goneText()
	case apierrors.IsForbidden(m.err):
		d := k8s.Classify(m.err)
		return d.Short + " · " + m.decorate(d.CanI).String()
	}
	return "describe failed: " + sanitize.Line(m.err.Error())
}

// gone reports a NotFound about the view's own object (`pods "web-1" not
// found`), not about something it needs, such as its namespace.
func (m Model) gone(err error) bool {
	var st apierrors.APIStatus
	if !apierrors.IsNotFound(err) || !errors.As(err, &st) {
		return false
	}
	return strings.Contains(st.Status().Message, `"`+m.name+`" not found`)
}

// goneText says the object no longer exists, as the view names it:
// "pod demo/web-1 not found: it was deleted".
func (m Model) goneText() string {
	what := sanitize.Line(m.name)
	if m.namespace != "" {
		what = sanitize.Line(m.namespace) + "/" + what
	}
	return sanitize.Line(string(m.kind)) + " " + what + " not found: it was deleted"
}

// outcomeStatus is the status for a fetch that ended in err after kubectl
// failed with kubectlErr: the server's refusal about its can-i, so y
// copies it, or else why the built-in describer wrote the text (or tried
// to). An object that is gone has none: the body says so in full, and a
// warning would outlive the view.
func (m Model) outcomeStatus(kubectlErr, err error) tea.Cmd {
	switch {
	case m.gone(err):
		return nil
	case apierrors.IsForbidden(err):
		return stale.Say(status.Error, "", err)
	}
	return fallbackStatus(kubectlErr, m.Command())
}

// decorate adds the flags the footer adds to c; the view without kubectl
// has none to add, since its client names no kubeconfig a paste could use.
func (m Model) decorate(c kubectl.Cmd) kubectl.Cmd {
	if m.kubectl.decorate == nil {
		return c
	}
	return m.kubectl.decorate(c)
}
