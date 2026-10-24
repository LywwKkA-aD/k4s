package dashboard

import (
	"context"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/k8s/dash"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/async"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

// refresh is the reply of one fetch.
type refresh struct {
	snap dash.Snapshot
}

// Update handles the size, the poller's ticks and replies, terminal focus
// and keys.
func (m Model) Update(msg tea.Msg) (views.View, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resized(msg.Width, msg.Height), nil
	case async.TickMsg:
		return m.onTick(msg)
	case async.Result[refresh]:
		return m.onRefresh(msg)
	case async.Result[k8s.LogTarget], async.Result[k8s.Containers], logsResolvingMsg:
		return m.onLogsReply(msg)
	case tea.FocusMsg:
		return m.onTerminalFocus(false)
	case tea.BlurMsg:
		return m.onTerminalFocus(true)
	case animFrameMsg:
		return m.onFrame(msg)
	case spinDueMsg:
		return m.onSpinDue(msg)
	case toastDoneMsg:
		return m.onToastDone(msg)
	case VersionMsg:
		return m.onVersion(msg), nil
	case tea.ColorProfileMsg:
		m.profile = msg.Profile
		if m.still() {
			m.mo = m.mo.halt()
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.onKey(msg)
	}
	return m, nil
}

// onLogsReply hands l's resolve and lookup replies, and the note that one
// is slow, to their handlers (deploy_logs.go, pod_logs.go).
func (m Model) onLogsReply(msg tea.Msg) (views.View, tea.Cmd) {
	switch msg := msg.(type) {
	case async.Result[k8s.LogTarget]:
		return m.onDeployLogs(msg)
	case async.Result[k8s.Containers]:
		return m.onPodLogs(msg)
	case logsResolvingMsg:
		return m, m.onLogsResolving(msg)
	}
	return m, nil
}

// plan is the refresh plan for now: force for r.
func (m Model) plan(force bool) dash.Plan {
	now := m.now()
	in := m.mem.snap.PlanInput(now.Sub(m.mem.start), m.poll.Enabled(), force, dash.Focus{
		Active:  true,
		Blurred: m.blurred,
		Idle:    now.Sub(m.lastKey),
		TopPods: m.lay.drawsTopPods(),
	})
	return dash.MakePlan(in)
}

// fetchCmd runs p against the current snapshot under the poller's Token,
// until the poller's timeout or the view closes, whichever comes first.
func (m Model) fetchCmd(p dash.Plan) tea.Cmd {
	fetch, prev, life := m.fetch, m.mem.snap, m.life
	return async.Run(m.poll.Token(), m.poll.Timeout(), func(ctx context.Context) (refresh, error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(life, cancel)()
		return refresh{snap: fetch(ctx, p, prev)}, nil
	})
}

func (m Model) onTick(msg async.TickMsg) (views.View, tea.Cmd) {
	var ok bool
	if m.poll, ok = m.poll.Due(msg); !ok {
		return m, nil
	}
	p := m.plan(false)
	if len(p.Due) == 0 {
		// A stretched cadence left nothing due on this tick: arm the next
		// one without a fetch.
		return m.settle(p, m.poll.Token(), nil)
	}
	return m, m.fetchCmd(p)
}

func (m Model) onRefresh(msg async.Result[refresh]) (views.View, tea.Cmd) {
	if !m.poll.Accept(msg.Token) {
		return m, nil // another view's reply, or one this view moved past
	}
	m.forced = false
	m.mo.spinning = false
	var note, motion, raised tea.Cmd
	if msg.Err == nil {
		var gone string
		var changes []change
		first, prev := !m.mem.loaded, m.mem.snap
		m.mem = m.mem.with(givenVersion(msg.Value.snap, m.version, m.versionErr))
		if !first {
			changes = changesBetween(prev, m.mem.snap)
			m.mem.ring = refreshed(withRing(m.mem.ring, changes), m.mem.snap)
		}
		m, gone = m.reflow()
		// A suggestion that left was fixed or outranked: the cursor
		// moving on says enough. A poll raised the note, not a key, so it
		// is a toast: it never replaces an error.
		if gone != "" && m.mem.focus.panel != dash.PanelOverview {
			note = toastCmd(status.Info, goneText(gone))
		}
		// The status row shows one message, and the note answers where
		// the user's cursor went: a toast that would go there yields to
		// it, kept in the ring.
		if note == nil || m.lay.kind == kindWide {
			m, raised = m.raise(changes)
		}
		m, motion = m.moved(first, prev, m.mem.snap)
	}
	next, cmd := m.settle(m.plan(false), msg.Token, msg.Err)
	return next, tea.Batch(cmd, note, motion, raised)
}

// settle ends the poll under tok: the next tick is armed at the plan's
// interval, which carries the blur, idle, size and 429 stretches, and
// never when watch is off.
func (m Model) settle(p dash.Plan, tok async.Token, err error) (Model, tea.Cmd) {
	m.cadence, m.slowed, m.next, m.login = p.Cadence, p.Slowed, p.Next, p.Login
	if p.Arm && p.Next > 0 {
		m.poll, _ = m.poll.WithInterval(p.Next) // not armed while busy: nothing to replace
	}
	var cmd tea.Cmd
	m.poll, cmd = m.poll.Done(tok, err)
	return m, cmd
}

// retime applies a changed focus, blur or idle state to the armed tick: a
// shorter interval re-arms it at once, a longer one applies from the next.
func (m Model) retime() (Model, tea.Cmd) {
	p := m.plan(false)
	m.cadence, m.slowed, m.next, m.login = p.Cadence, p.Slowed, p.Next, p.Login
	if !p.Arm || p.Next <= 0 {
		return m, nil
	}
	var cmd tea.Cmd
	m.poll, cmd = m.poll.WithInterval(p.Next)
	return m, cmd
}

func (m Model) onTerminalFocus(blurred bool) (views.View, tea.Cmd) {
	if m.blurred == blurred {
		return m, nil
	}
	m.blurred = blurred
	if blurred {
		m.mo = m.mo.halt()
	}
	return m.retime()
}

func (m Model) onKey(msg tea.KeyPressMsg) (views.View, tea.Cmd) {
	m.lastKey = m.now()
	m, wake := m.retime() // a key ends the idle stretch
	next, cmd := m.handleKey(msg)
	return next, tea.Batch(wake, cmd)
}

func (m Model) handleKey(msg tea.KeyPressMsg) (views.View, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.refresh):
		return m.onRefreshKey()
	case key.Matches(msg, m.keys.watch):
		return m.onWatchKey()
	case key.Matches(msg, m.keys.enter):
		return m.onEnter()
	case key.Matches(msg, m.keys.logs):
		return m.onLogs()
	case key.Matches(msg, m.keys.zoom) && m.client != nil:
		return m.onZoom()
	case key.Matches(msg, m.keys.sort) && m.mem.focus.panel == dash.PanelTopPods:
		m.mem.topByMemory = !m.mem.topByMemory
		return m.relayout(), nil
	}
	if m.client == nil {
		return m, nil
	}
	return m.move(msg)
}

func (m Model) onRefreshKey() (views.View, tea.Cmd) {
	if m.fetch == nil {
		return m, statusCmd(status.Warn, "not connected: nothing to refresh")
	}
	var ok bool
	if m.poll, ok = m.poll.Begin(); !ok {
		return m, statusCmd(status.Info, "refresh already running")
	}
	m.forced = true
	fetch := m.fetchCmd(m.plan(true))
	m, spin := m.spinLater()
	return m, tea.Batch(fetch, spin)
}

func (m Model) onWatchKey() (views.View, tea.Cmd) {
	if m.fetch == nil {
		return m, statusCmd(status.Warn, "not connected: nothing to watch")
	}
	m.mem.paused = !m.mem.paused
	if m.mem.paused {
		m.mem.pausedAt = m.now()
	}
	var cmd tea.Cmd
	m.poll, cmd = m.poll.WithEnabled(!m.mem.paused)
	return m, tea.Batch(cmd, statusCmd(status.Info, m.watchNote()))
}

// move handles the focus keys: tab and shift+tab through the panels, 0 to
// 7 to jump, the arrows beside and through rows. h and l move nothing: l
// is logs.
func (m Model) move(msg tea.KeyPressMsg) (views.View, tea.Cmd) {
	f := m.mem.focus
	switch {
	case key.Matches(msg, m.keys.next):
		f = f.cycle(m.order(), +1)
	case key.Matches(msg, m.keys.prev):
		f = f.cycle(m.order(), -1)
	case key.Matches(msg, m.keys.left):
		f = f.at(m.lay.neighbour(f.panel, -1))
	case key.Matches(msg, m.keys.right):
		f = f.at(m.lay.neighbour(f.panel, +1))
	case key.Matches(msg, m.keys.up):
		f = f.up(m.rows(f.panel))
	case key.Matches(msg, m.keys.down):
		f = f.down(m.rows(f.panel))
	case key.Matches(msg, m.keys.jump):
		return m.jump(dash.Panel(msg.Code - '0'))
	default:
		return m, nil
	}
	if f.panel == m.mem.focus.panel && f.row == m.mem.focus.row {
		return m, nil
	}
	return m.focusOn(f)
}

// focusOn moves the focus to f, sweeping the border of a panel newly
// focused.
func (m Model) focusOn(f focus) (views.View, tea.Cmd) {
	moved := f.panel != m.mem.focus.panel
	m.mem.focus = f
	m = m.relayout()
	if !moved {
		return m, nil
	}
	return m.sweepFocus(f.panel)
}

// order is the tab order: the banner, then every panel on screen.
func (m Model) order() []dash.Panel {
	return append([]dash.Panel{dash.PanelOverview}, m.lay.visible()...)
}

// jump focuses panel p; one this size leaves out opens zoomed.
func (m Model) jump(p dash.Panel) (views.View, tea.Cmd) {
	_, placed := m.lay.placeOf(p)
	switch {
	case placed || p == dash.PanelOverview:
		return m.focusOn(m.mem.focus.at(p))
	case !m.present(p) || m.lay.w == 0:
		return m, statusCmd(status.Info, m.hiddenText(p))
	}
	f := m.mem.focus.at(p)
	f.zoom = p
	next, cmd := m.focusOn(f)
	if d, ok := next.(Model); ok && d.lay.zoom != p {
		return d, statusCmd(status.Info, m.hiddenText(p))
	}
	return next, cmd
}

// hiddenText says why panel p is not on screen.
func (m Model) hiddenText(p dash.Panel) string {
	name, sh, k := panelLabel(p), m.shown(), m.mem.snap.K3s
	switch {
	case p == dash.PanelK3s && !sh.k3s && k.Hidden == "no kube-system access":
		return joinNotes(name+": kube-system is not readable", m.command(k.CanI))
	case p == dash.PanelK3s && !sh.k3s:
		return name + ": not a k3s cluster"
	case p == dash.PanelTopPods && !sh.top:
		return name + ": no metrics-server"
	}
	return name + " is hidden at this size: widen the terminal"
}

// command is c as the status row prints it for pasting, with the flags
// this session needs.
func (m Model) command(c dash.Cmd) string {
	return kubectl.Decorate(toKubectl(c), m.session).String()
}

func statusCmd(level status.Level, text string) tea.Cmd {
	msg := views.StatusMsg{Level: level, Text: text}
	return func() tea.Msg { return msg }
}
