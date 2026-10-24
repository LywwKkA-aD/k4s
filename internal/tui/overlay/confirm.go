package overlay

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/keys"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
)

// Confirm is a yes/no question. Yes is sent on Enter, No on n, q or Esc; a
// nil message just closes. y is not an answer: over a confirm it copies
// the command, as everywhere outside a text prompt. YesHint and NoHint
// say what Enter and n do in the footer's hints, "yes" and "no" when
// empty.
type Confirm struct {
	Title    string
	Question string
	Hint     string
	YesHint  string
	NoHint   string
	Yes      tea.Msg
	No       tea.Msg
}

type confirm struct {
	spec   Confirm
	opened time.Time
	now    func() time.Time
}

// NewConfirm opens spec, reading the time from now. Keys that arrive within
// Grace of opening are dropped.
func NewConfirm(spec Confirm, now func() time.Time) Overlay {
	return confirm{spec: spec, opened: now(), now: now}
}

// restoreNamed is how many saved forwards the restore question names; the
// rest are counted, so the popup stays short.
const restoreNamed = 3

// NewRestore asks whether to revive the port-forwards an earlier session
// saved, which forwards names ("pod/web · demo · 8080 → 80"): the first
// restoreNamed, then how many more. The answer is a RestoreDecisionMsg.
// clusters, when given, name the clusters they were saved for, one
// "ctx · host" line each, so the user sees which cluster a stock
// "default" context means.
func NewRestore(forwards []string, now func() time.Time, clusters ...string) Overlay {
	noun := "forwards"
	if len(forwards) == 1 {
		noun = "forward"
	}
	lines := []string{fmt.Sprintf("Found %d saved %s from a previous session:", len(forwards), noun)}
	for i, f := range forwards {
		if i == restoreNamed {
			lines = append(lines, fmt.Sprintf("  +%d more", len(forwards)-restoreNamed))
			break
		}
		lines = append(lines, "  "+sanitize.Line(f))
	}
	if len(clusters) > 0 {
		lines = append(lines, "saved for:")
		for _, c := range clusters {
			lines = append(lines, "  "+sanitize.Line(c))
		}
	}
	return NewConfirm(Confirm{
		Title:    "restore port-forwards",
		Question: strings.Join(lines, "\n"),
		Hint:     "Enter revive all · n / Esc skip · :pf to manage later",
		YesHint:  "revive all",
		NoHint:   "skip",
		Yes:      RestoreDecisionMsg{Revive: true},
		No:       RestoreDecisionMsg{Revive: false},
	}, now)
}

// Update answers on Enter, n, q or Esc once the grace period is over.
func (c confirm) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok || c.now().Sub(c.opened) < Grace {
		return c, nil
	}
	switch {
	case keys.IsEnter(k):
		return c.answer(c.spec.Yes)
	case keys.IsEsc(k):
		return c.answer(c.spec.No)
	}
	switch k.String() {
	case "n", "N", "q":
		return c.answer(c.spec.No)
	}
	return c, nil
}

func (confirm) answer(msg tea.Msg) (Overlay, tea.Cmd) {
	if msg == nil {
		return nil, nil
	}
	return nil, send(msg)
}

// Hints implements Hinter.
func (c confirm) Hints() []key.Binding {
	return []key.Binding{hint("enter", orWord(c.spec.YesHint, "yes")), hint("n/esc", orWord(c.spec.NoHint, "no"))}
}

// orWord is s, or word when s is empty.
func orWord(s, word string) string {
	if s == "" {
		return word
	}
	return s
}

// View is the title, the question and the keys.
func (c confirm) View(width int) string {
	return rows(width,
		styles.PopupTitle.Render(c.spec.Title),
		"",
		c.spec.Question,
		"",
		styles.Hint.Render(c.spec.Hint),
	)
}
