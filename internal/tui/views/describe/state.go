package describe

import (
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/tui/pager"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// State implements views.Stateful: where the reader is in the text, the
// committed search in Filter and the match it is on in Cursor.
func (m Model) State() views.State {
	mk := m.pager.Mark()
	return views.State{Filter: mk.Query, Cursor: mk.Match, Line: mk.Line}
}

// Restore implements views.Restorer: the search comes back at once, the
// line and the match once the text has been fetched again.
func (m Model) Restore(st views.State) (views.View, tea.Cmd) {
	m.pager = m.pager.Resume(pager.Mark{Query: st.Filter, Match: st.Cursor, Line: st.Line})
	return m, nil
}
