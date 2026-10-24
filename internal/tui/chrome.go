package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/cellbuf"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/overlay"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// bodyHeight returns the number of lines available between header and footer,
// computed from the *current* chrome so we match whatever lipgloss actually
// rendered.
func (m Model) bodyHeight() int {
	return m.heightBetween(m.renderHeader(), m.renderFooter())
}

// heightBetween is bodyHeight for a header and a footer already rendered.
func (m Model) heightBetween(header, footer string) int {
	h := m.height - lipgloss.Height(header) - lipgloss.Height(footer)
	if h < 1 {
		return 1
	}
	return h
}

// View is the full-screen frame: the composed screen on the alternate
// screen buffer, blank while the first frame waits for the terminal's
// background.
func (m Model) View() tea.View {
	content := ""
	if !m.holdFrame {
		content = m.render()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = m.windowTitle()
	// The dashboard polls slower while the terminal is in the background.
	v.ReportFocus = true
	return v
}

// render composes header / body / footer. A popup overlay covers the
// body while it is open; the command bar is one line by design and sits in
// the footer instead.
func (m Model) render() string {
	header := m.renderHeader()
	footer := m.renderFooter()

	bodyHeight := m.heightBetween(header, footer)
	bodyWidth := max(m.width, 0)

	content := m.current.View()
	if m.overlay != nil && overlay.PlacementOf(m.overlay) == overlay.Popup {
		content = m.renderPopup(bodyWidth, bodyHeight)
	}

	key := frameKey{header: header, body: content, footer: footer, width: bodyWidth, height: bodyHeight}
	if frame, ok := m.frames.get(key); ok {
		return frame
	}
	body := fit(lipgloss.NewStyle().Height(bodyHeight).MaxHeight(bodyHeight), bodyWidth, content)
	frame := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	m.frames.put(key, frame)
	return frame
}

// fit renders s with st at width w. Lines wider than the space inside the
// padding are wrapped with x/cellbuf first, as the chrome has always been:
// lipgloss's own wrap breaks styled lines elsewhere, which moves the
// selected row of a table that is wider than the terminal.
func fit(st lipgloss.Style, w int, s string) string {
	if wrapAt := w - st.GetHorizontalPadding(); wrapAt > 0 {
		s = cellbuf.Wrap(s, wrapAt, "")
	}
	return st.Width(w).Render(s)
}

// renderPopup draws the open overlay as a bordered card centred in the
// body, its content cut to fit inside the card. A card taller than the
// body keeps its border: the content loses rows at the bottom instead,
// the last row left saying so.
func (m Model) renderPopup(width, height int) string {
	inner := width - styles.PopupBox.GetHorizontalFrameSize()
	room := max(height-styles.PopupBox.GetVerticalFrameSize(), 1)
	box := styles.PopupBox.Render(cutRows(m.overlay.View(inner), room))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

// cutRows is s cut to its first n rows, the last of them "…" when any
// were cut; a single row is kept as it is.
func cutRows(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	kept := slices.Clone(lines[:n])
	if n > 1 {
		kept[n-1] = "…"
	}
	return strings.Join(kept, "\n")
}

// renderHeader is one line over a rule. The line is fitted to the width
// (see layoutHeader), so the body height never depends on what it says.
func (m Model) renderHeader() string {
	w := max(m.width, 0)
	inner := max(w-styles.Header.GetHorizontalPadding(), 0)
	return fit(styles.Header, w, layoutHeader(m.headerParts(), inner))
}

// renderFooter is always two rows under the rule: the command bar, the
// status message or the key hints first, the kubectl command second. Each
// row is cut to the width with an ellipsis, so the body height never
// depends on what the footer says.
func (m Model) renderFooter() string {
	w := max(m.width, 0)
	cw := max(w-styles.Footer.GetHorizontalFrameSize(), 1)
	rows := []string{m.footerTopRow(cw), m.footerCommandRow(cw)}
	return styles.Footer.Width(w).Render(strings.Join(rows, "\n"))
}

func (m Model) footerTopRow(width int) string {
	if m.overlay != nil && overlay.PlacementOf(m.overlay) == overlay.Footer {
		return m.overlay.View(width)
	}
	if msg, ok := m.status.Current(m.now()); ok {
		return statusStyle(msg.Level).Render(ansi.Truncate(statusMark(msg.Level)+msg.Text, width, "…"))
	}
	return styles.Hint.Render(ansi.Truncate(strings.Join(m.footerBindings(), "  ·  "), width, "…"))
}

// statusMark leads a status message with the dashboard's glyph for its
// level, so the level never shows by colour alone: mono, NO_COLOR and a
// reader who cannot tell the colours apart still see it. Info is neutral
// progress and has none.
func statusMark(level status.Level) string {
	switch level {
	case status.OK:
		return styles.GlyphOK + " "
	case status.Warn:
		return styles.GlyphWarn + " "
	case status.Error, status.Alert:
		return styles.GlyphErr + " "
	}
	return ""
}

// footerCommandRow is the active command as the user would paste it:
// with the --context and --kubeconfig it needs to reach this cluster, and
// ApproxMark in front when k4s does not do exactly what it says.
// Quoting keeps a namespace or context from the kubeconfig whole for the
// shell, not inert for the terminal, so the row is drawn sanitized while
// y copies the command as it is.
func (m Model) footerCommandRow(width int) string {
	shown := sanitize.Line(m.decorate(m.activeCommand()).Display())
	if shown == "" {
		return ""
	}
	return styles.KubectlHint.Render(ansi.Truncate(shown, width, "…"))
}

// footerBindings are the key hints. While a popup has the keyboard they
// are its keys (overlay.Hinter), y copy among them over a popup that
// previews a command and takes no text; the view's do nothing until it
// closes. Otherwise they are the view's own, then ? help, then the
// root's. The row is cut to the width, so the root's keys, which ? lists
// on every view, are the first a narrow terminal loses, and the view's,
// the watch state among them, the last. ctrl+c is in ? only; esc is
// hinted where it does something (escActs), and o on a view with an
// object to open (views.Selection; elsewhere o just says there is none).
func (m Model) footerBindings() []string {
	if hints, ok := overlay.HintsOf(m.overlay); ok {
		bindings := hintLabels(hints)
		if _, previews := overlay.CommandOf(m.overlay); previews && !overlay.TakesText(m.overlay) {
			bindings = append(bindings, m.keys.Copy.Help().Key+" copy")
		}
		return bindings
	}
	bindings := hintLabels(m.current.Help())
	bindings = append(bindings, m.keys.Help.Help().Key+" help", m.quitHint())
	if m.escActs() {
		bindings = append(bindings, m.keys.Back.Help().Key+" back")
	}
	bindings = append(bindings, m.keys.Command.Help().Key+" command", m.keys.Copy.Help().Key+" copy")
	if _, ok := m.current.(views.Selection); ok {
		bindings = append(bindings, m.keys.YAML.Help().Key+" yaml")
	}
	return bindings
}

// hintLabels are bs as hints, "key desc"; a binding without both is left
// out.
func hintLabels(bs []key.Binding) []string {
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		if h := b.Help(); h.Key != "" && h.Desc != "" {
			out = append(out, h.Key+" "+h.Desc)
		}
	}
	return out
}

// quitHint is q's hint: home, or quit on the dashboard.
func (m Model) quitHint() string {
	if m.current.Title() == viewDashboard {
		return m.keys.Quit.Help().Key + " quit"
	}
	return m.keys.Quit.Help().Key + " home"
}

// escActs reports whether Esc would do anything: bring a previous view
// back, or take a step back in the view (views.BackHandler), which is
// asked only when there is no history, since the answer is then needed.
// On the dashboard's banner with nothing behind it Esc does nothing.
func (m Model) escActs() bool {
	if len(m.history) > 0 {
		return true
	}
	if s, ok := m.current.(stepper); ok {
		return s.CanStepBack()
	}
	b, ok := m.current.(views.BackHandler)
	if !ok {
		return false
	}
	_, _, used := b.Back()
	return used
}

// stepper is a views.BackHandler that tells whether Esc would take a step
// without taking it: the hints are drawn on every frame, and the
// dashboard's Back lays the screen out again.
type stepper interface {
	CanStepBack() bool
}

// activeCommand is the command the footer's second row shows: the open
// overlay's when it previews one (the tail prompt, the container picker),
// else the one the status row is about (the kubectl debug command after a
// missing shell), else the active view's.
func (m Model) activeCommand() kubectl.Cmd {
	cmd, _ := m.commandOver(m.status.Command(m.now()))
	return cmd
}

// commandOver is activeCommand given the status row's command, if any;
// about reports that the status supplied it.
func (m Model) commandOver(statusCmd kubectl.Cmd, shown bool) (cmd kubectl.Cmd, about bool) {
	if cmd, ok := overlay.CommandOf(m.overlay); ok {
		return cmd, false
	}
	if shown {
		return statusCmd, true
	}
	return m.current.Command(), false
}
