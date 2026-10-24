package stale

import (
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// NamespaceHint is the way in when RBAC forbids listing every namespace
// and the kubeconfig context names none to fall back to.
const NamespaceHint = ":ns <name> picks one"

// CopyCanI stands in a status for the can-i the status is about: the
// footer's command row shows it, decorated like every footer command, and
// y copies it.
const CopyCanI = "y copies the kubectl auth can-i command"

// Describe words err for an error body, "" for nil: the classified Short
// and Hint, with NamespaceHint between them when RBAC refused a list
// across every namespace. A refusal's can-i is decorated for s as the
// footer decorates commands, so pasted into the shell that started k4s it
// asks the cluster and user k4s shows.
func Describe(err error, s kubectl.Session) string {
	d := k8s.Classify(err)
	hint := d.Hint
	if !d.CanI.IsZero() {
		hint = kubectl.Decorate(d.CanI, s).String()
	}
	return join(lead(d), hint)
}

// Say is the status for err at level, led by prefix ("logs of web: "); nil
// for nil. A refusal is a views.StatusAboutMsg about its can-i: the text
// names it (CopyCanI) and the root decorates the command for the footer
// and y. Any other error is a views.StatusMsg with Describe's words.
func Say(level status.Level, prefix string, err error) tea.Cmd {
	if err == nil {
		return nil
	}
	msg := message(About(level, prefix, err))
	return func() tea.Msg { return msg }
}

// About is the status Say sends for err, as a value, for the root, which
// sets its status row itself; its Cmd is zero when err names no command.
func About(level status.Level, prefix string, err error) views.StatusAboutMsg {
	return statusOf(level, prefix, k8s.Classify(err))
}

// statusOf is the status Say sends for d: a views.StatusAboutMsg, whose
// Cmd is zero when d names no command.
func statusOf(level status.Level, prefix string, d k8s.Diagnosis) views.StatusAboutMsg {
	text := prefix + join(lead(d), d.Hint)
	if !d.CanI.IsZero() {
		text = prefix + join(lead(d), CopyCanI)
	}
	return views.StatusAboutMsg{StatusMsg: views.StatusMsg{Level: level, Text: text}, Cmd: d.CanI}
}

// message is what a status carries as a tea.Msg: a views.StatusMsg when it
// is about no command, so a view that says no can-i sends what it always
// sent.
func message(m views.StatusAboutMsg) tea.Msg {
	if m.Cmd.IsZero() {
		return m.StatusMsg
	}
	return m
}

// lead is d's Short, followed by NamespaceHint for a refused list across
// every namespace.
func lead(d k8s.Diagnosis) string {
	if d.Kind == k8s.KindForbidden && d.AllNamespaces {
		return d.Short + " · " + NamespaceHint
	}
	return d.Short
}

// join is text, followed by " · " and hint when there is one.
func join(text, hint string) string {
	if hint == "" {
		return text
	}
	return text + " · " + hint
}

// Fallback reports whether a list view should answer err by listing
// contextNS, the kubeconfig context's namespace, instead: RBAC refused a
// list across every namespace and the context names one. say is the
// status that tells the user, about the can-i that would explain the
// refusal. Without a context namespace there is no fallback, and Describe
// points at :ns instead.
func Fallback(err error, contextNS string) (say tea.Cmd, ok bool) {
	d := k8s.Classify(err)
	if d.Kind != k8s.KindForbidden || !d.AllNamespaces || contextNS == "" {
		return nil, false
	}
	msg := views.StatusAboutMsg{
		StatusMsg: views.StatusMsg{Level: status.Warn, Text: "cluster-wide list forbidden; showing " + contextNS + " · " + CopyCanI},
		Cmd:       d.CanI,
	}
	return func() tea.Msg { return msg }, true
}
