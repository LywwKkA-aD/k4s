package views

import (
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/async"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
)

// WatchToggled is the status w answers with once it toggled p, in every
// view that refreshes: a narrow footer cuts the w hint, so the key says
// what it did (async.Poller.WatchNote).
func WatchToggled(p async.Poller) tea.Cmd {
	msg := StatusMsg{Level: status.Info, Text: p.WatchNote()}
	return func() tea.Msg { return msg }
}
