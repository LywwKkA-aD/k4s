package events

import (
	tea "charm.land/bubbletea/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
)

// detail is the API's own text behind a forbidden list, made inert, for
// the body under the explanation; "" otherwise.
func detail(err error) string {
	if !apierrors.IsForbidden(err) {
		return ""
	}
	return sanitize.Line(err.Error())
}

// fallbackSay is what the view says when it can answer a forbidden -A by
// listing the context's namespace: once, and only when the context names
// one. The pods, deployments, services and top views decide the same way
// (stale.Fallback).
func (m Model) fallbackSay(err error) (tea.Cmd, bool) {
	if err == nil || m.namespace != "" || m.fellBack || m.client == nil {
		return nil, false
	}
	return stale.Fallback(err, m.client.ContextNamespace)
}
