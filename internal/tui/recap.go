package tui

import (
	"fmt"
	"io"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/sanitize"
	"github.com/LywwKkA-aD/k4s/internal/tui/overlay"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// maxRecap is how many commands the exit recap prints.
const maxRecap = 15

// recapTitle heads the recap in the shell's scrollback.
const recapTitle = "kubectl commands from this k4s session:"

// recap is the distinct kubectl commands the session led to, as the
// footer last showed them (decorated, ≈ included), least recently used
// first. A command seen again moves to the end; past maxRecap the least
// recently used goes. It is a value: add returns a new recap.
type recap struct {
	lines []string
}

// add records c, unless it sets a session flag (kubectl.CheckFlags): the
// recap is printed to be pasted.
func (r recap) add(c kubectl.Cmd) recap {
	line := sanitize.Line(c.Display())
	if line == "" || kubectl.CheckFlags(c) != nil {
		return r
	}
	if n := len(r.lines); n > 0 && r.lines[n-1] == line {
		return r
	}
	// A line with the ≈ mark gained or lost (describe falling back to the
	// built-in describer) is the same command, kept as last shown.
	out := make([]string, 0, len(r.lines)+1)
	for _, l := range r.lines {
		if unmarked(l) != unmarked(line) {
			out = append(out, l)
		}
	}
	out = append(out, line)
	return recap{lines: out[max(len(out)-maxRecap, 0):]}
}

// noteRecap records the command behind an exec or a port-forward the user
// asked for. Views record theirs through noteViewCommand. Any other
// message changes nothing.
func (m Model) noteRecap(msg tea.Msg) Model {
	var cmd kubectl.Cmd
	switch msg := msg.(type) {
	case views.ExecRequestMsg:
		cmd, _ = views.ExecCommand(msg)
	case overlay.ForwardChosenMsg:
		cmd = portForwardCommand(msg)
	default:
		return m
	}
	m.recap = m.recap.add(m.decorate(cmd))
	return m
}

// unmarked is a recap line without the leading ≈ mark.
func unmarked(line string) string {
	return strings.TrimPrefix(line, kubectl.ApproxMark+" ")
}

// noteViewCommand records the command of the view on screen when it is
// installed and after it handled a message, so one a key changed in place
// (p in logs, W in events, n and s in top) is recorded too. The dashboard
// and the forwards view are left out: their command follows a cursor, and
// going home is not a command the user asked for. A forward the user
// starts is recorded when it is chosen.
func (m Model) noteViewCommand() Model {
	if m.current == nil {
		return m
	}
	switch m.current.Title() {
	case viewDashboard, viewForwards:
		return m
	}
	m.recap = m.recap.add(m.decorate(m.current.Command()))
	return m
}

// portForwardCommand is `kubectl port-forward -n <ns> <kind>/<name> <l>:<r>`
// for the forward the user chose, the zero Cmd for names kubectl would
// reject. It matches the forwards view's command for the same row.
func portForwardCommand(c overlay.ForwardChosenMsg) kubectl.Cmd {
	r := c.Request
	if kubectl.CheckLabel("namespace", r.Namespace) != nil || kubectl.CheckSubdomain(r.Kind, r.Name) != nil {
		return kubectl.Cmd{}
	}
	return kubectl.New("port-forward", "-n", r.Namespace, r.Kind+"/"+r.Name, fmt.Sprintf("%d:%d", c.Local, c.Remote))
}

// Recap returns the kubectl commands the session led to, oldest first, at
// most 15 and each one once: the views opened, describe, logs, exec and
// port-forward, and the commands a key changed in place, with the flags a
// pasted copy needs.
func (m Model) Recap() []string {
	return slices.Clone(m.recap.lines)
}

// WriteRecap prints lines (see Recap) under a title, one command per line,
// so they stay in the shell's scrollback after the TUI has gone. Nothing
// is printed for no lines.
func WriteRecap(w io.Writer, lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w, recapTitle); err != nil {
		return fmt.Errorf("write recap: %w", err)
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(w, "  "+l); err != nil {
			return fmt.Errorf("write recap: %w", err)
		}
	}
	return nil
}
