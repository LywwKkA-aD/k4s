package pager

import "regexp"

// Mark is where a reader was in the text: the committed search, the match
// they were on and the first line shown. The zero Mark is the top of the
// text without a search.
type Mark struct {
	Query string
	Match int
	Line  int
}

// Mark returns where the reader is. A query still being typed is not
// kept.
func (m Model) Mark() Mark {
	mk := Mark{Query: m.query, Line: m.vp.YOffset()}
	if m.query != "" {
		mk.Match = m.current
	}
	return mk
}

// Resume brings a reader back to mk, as a host rebuilt on Esc does: the
// search is committed at once, and the line and the match are taken when
// the text arrives (SetContent or Refresh), clamped to it, and only then.
func (m Model) Resume(mk Mark) Model {
	if mk.Query != "" {
		m.query, m.pattern = mk.Query, patternOf(mk.Query)
	}
	m.resume, m.resuming = mk, true
	return m.rewrap()
}

// resumed puts the reader where Resume asked, once text has arrived.
func (m Model) resumed() Model {
	if !m.resuming {
		return m
	}
	m.resuming = false
	m.current = min(max(m.resume.Match, 0), max(len(m.matches)-1, 0))
	m.vp.SetYOffset(m.resume.Line)
	return m
}

// patternOf matches query anywhere, ignoring case.
func patternOf(query string) *regexp.Regexp {
	return regexp.MustCompile("(?i)" + regexp.QuoteMeta(query))
}
