package logs

import (
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// ReadToEnd is a logs view, for tests, that reads finite logs to their
// end. Once none of its streams is live its session stops: no reader is
// left to send an event, so the read the view re-arms answers at once
// instead of waiting on the streams for good. Driven by an Injected
// driver, every read is waited for, however slowly a loaded machine
// schedules the readers, so no line is lost to a deadline and the drive
// ends with the last one. A view whose streams have ended attaches no
// reader again: what it does next is not read.
type ReadToEnd struct{ Model }

// Update implements views.View.
func (r ReadToEnd) Update(msg tea.Msg) (views.View, tea.Cmd) {
	next, cmd := r.Model.Update(msg)
	m, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	if len(m.streams.inPhase(phaseLive)) == 0 {
		m.sess.stop()
	}
	return ReadToEnd{m}, cmd
}
