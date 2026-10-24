package dash

import "time"

// A crash-looping pod shows Running (Init:1/2 for an init container) for a
// few seconds after each restart, between kubelet's back-offs, and Error
// before the next one. Read one list at a time it would clear and fail
// again every cycle. So a pod k4s saw crash stays flagged as the crash it
// last saw while it runs again, until its last restart is restartSettle
// old. kubelet itself forgets a container's crash back-off only after
// twice its 5-minute cap without a failure, and the RESTARTS column's
// "(4m ago)" is all this needs: no request, one small map of the pods
// seen crashing.

// restartSettle is how long a pod that runs again after a crash stays
// flagged, counted from its last restart.
const restartSettle = 10 * time.Minute

// podID tells pods of one list apart: a Table across all namespaces has
// no namespace, and the node keeps two same-named pods apart there.
type podID struct{ name, namespace, node string }

func idOf(r podRow) podID { return podID{r.name, r.namespace, r.node} }

// crashMemory is what to remember after a pods list: every pod crashing
// now, and every pod remembered that runs again but is still settling,
// with the crash k4s last saw. It is a new map; pods that left are gone,
// and pods the list does not tell apart (two db-0 on one node, across all
// namespaces) are not remembered, so one's crash never sticks to another.
func crashMemory(prev map[podID]string, rows []podRow, now time.Time) map[podID]string {
	seen := make(map[podID]int, len(rows))
	for _, r := range rows {
		seen[idOf(r)]++
	}
	out := map[podID]string{}
	for _, r := range rows {
		if seen[idOf(r)] > 1 {
			continue
		}
		c := classOf(r.status, r.ready, r.readyOf, r.readyOK)
		if c == ClassCrash {
			out[idOf(r)] = r.status
			continue
		}
		if reason, ok := prev[idOf(r)]; ok && settling(c, r, now) {
			out[idOf(r)] = reason
		}
	}
	return out
}

// settling reports a pod that runs, runs its init containers again, or
// ran to completion, after a restart less than restartSettle ago.
func settling(c Class, r podRow, now time.Time) bool {
	switch c {
	case ClassOK, ClassNotReady, ClassDone, ClassPending:
		return !r.lastRestart.IsZero() && now.Sub(r.lastRestart) < restartSettle
	default:
		return false
	}
}

// podClass is r's class and the STATUS word it counts under: a pod still
// settling after a crash k4s saw is that crash.
func (s store) podClass(r podRow, now time.Time) (Class, string) {
	c := classOf(r.status, r.ready, r.readyOf, r.readyOK)
	if reason, ok := s.crashing[idOf(r)]; ok && settling(c, r, now) {
		return ClassCrash, reason
	}
	return c, r.status
}
