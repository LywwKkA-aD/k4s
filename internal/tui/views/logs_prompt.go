package views

import (
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
)

// OwnersGuessedNote is the status for a log target whose owners were
// guessed, "" when they were listed: the can-i that would tell, decorated
// for s. It is spelled out rather than handed to the footer, since the
// prompt it goes with takes the footer's command row and y.
func OwnersGuessedNote(t k8s.LogTarget, s kubectl.Session) string {
	if !t.OwnersGuessed {
		return ""
	}
	canI := t.OwnersCanI()
	if canI.IsZero() {
		return "owners guessed"
	}
	return "owners guessed: " + kubectl.Decorate(canI, s).String()
}

// LogsPromptFor is the request the resolved log target t of ref leads to:
// the container picker when its pods run several containers, init
// containers and native sidecars counted, else the tail prompt. A single
// container is named, so a pod with an injected sidecar still streams the
// workload's own. detached marks a target the cursor has left since it
// was asked for.
func LogsPromptFor(ref ResourceRef, t k8s.LogTarget, detached bool) tea.Msg {
	pods := t.PodNames()
	if len(t.Containers) > 1 {
		return ContainerPromptRequestMsg{
			Namespace: ref.Namespace, Pods: pods, Containers: t.Containers, Init: t.Init, NextKind: "logs",
			Target: ref, Logs: t, Detached: detached,
		}
	}
	container := ""
	if len(t.Containers) == 1 {
		container = t.Containers[0]
	}
	return TailPromptRequestMsg{
		Namespace: ref.Namespace, Pods: pods, Container: container,
		Target: ref, Logs: t, Detached: detached,
	}
}
