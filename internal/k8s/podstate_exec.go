package k8s

import (
	"strconv"

	"github.com/LywwKkA-aD/k4s/internal/sanitize"
)

// ExecRefusal says why kubectl exec cannot open a shell in the named
// container ("" is the one kubectl picks without -c), or "" when it can
// try: a pod that ran to completion or failed runs nothing, and a
// container that is not running has no process to exec into. A container
// the state does not list is left to kubectl, which says what is wrong.
// The text is inert.
func (s PodState) ExecRefusal(container string) string {
	if s.Finished() {
		return "the pod has ended (" + sanitize.Line(s.Phase) + "), no container runs"
	}
	c, ok := s.Container(container)
	if !ok || c.Running {
		return ""
	}
	why := "container " + sanitize.Line(c.Name) + " is not running"
	switch {
	case c.Waiting != "":
		return why + " (waiting: " + sanitize.Line(c.Waiting) + ")"
	case c.Exit != nil:
		return why + " (exited: " + exitText(*c.Exit) + ")"
	}
	return why
}

// exitText is "Error, exit 2", or "exit 137" when the runtime gave no
// reason.
func exitText(e ContainerExit) string {
	code := "exit " + strconv.Itoa(int(e.Code))
	if e.Reason == "" {
		return code
	}
	return sanitize.Line(e.Reason) + ", " + code
}
