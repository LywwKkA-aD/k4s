package overlay

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
)

// login is a Confirm that previews the command it would run, so the footer
// shows it and y copies it.
type login struct {
	Overlay
	run kubectl.Cmd
}

// NewLogin asks whether to log in to context in a terminal, for a
// credential plugin that cannot prompt while k4s owns it. run is the
// command that logs in (`kubectl version`; the root adds --context); Yes
// is sent on Enter, No on n, q or Esc.
func NewLogin(context string, run kubectl.Cmd, yes, no tea.Msg, now func() time.Time) Overlay {
	return login{
		Overlay: NewConfirm(Confirm{
			Title: "log in",
			Question: "Context " + sanitize.Line(context) + " needs a login.\n" +
				"Its credential plugin cannot prompt while k4s owns the terminal.\n" +
				"Give kubectl the terminal to log in?",
			Hint:    "Enter runs the kubectl command below · n / Esc skip",
			YesHint: "log in",
			NoHint:  "skip",
			Yes:     yes,
			No:      no,
		}, now),
		run: run,
	}
}

func (l login) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	next, cmd := l.Overlay.Update(msg)
	if next == nil {
		return nil, cmd
	}
	l.Overlay = next
	return l, cmd
}

// Hints implements Hinter: the confirm's.
func (l login) Hints() []key.Binding {
	hints, _ := HintsOf(l.Overlay)
	return hints
}

// Command implements Commander.
func (l login) Command() kubectl.Cmd { return l.run }
