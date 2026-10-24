// Package namespaces is the namespace list view; selecting a row emits a
// NamespaceSelectedMsg the root model handles to switch the active namespace.
// When RBAC forbids listing namespaces, the view offers a prompt to type
// one instead, over the namespaces the session is known to use.
package namespaces

import (
	"context"
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"

	"github.com/LywwKkA-aD/k4s/internal/k8s"
	"github.com/LywwKkA-aD/k4s/internal/kubectl"
	"github.com/LywwKkA-aD/k4s/internal/tui/async"
	"github.com/LywwKkA-aD/k4s/internal/tui/columns"
	"github.com/LywwKkA-aD/k4s/internal/tui/filter"
	"github.com/LywwKkA-aD/k4s/internal/tui/stale"
	"github.com/LywwKkA-aD/k4s/internal/tui/status"
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

const (
	// listTimeout bounds one list. Namespaces are few, so the 15s budget
	// of an all-namespaces list does not apply.
	listTimeout  = 5 * time.Second
	minTableRows = 5
	allRowName   = "<all>"
)

// Model is the namespaces list view.
type Model struct {
	client *k8s.Client
	// poll owns the refresh cadence and fences replies: a list answered
	// for another instance of this view carries another Token.
	poll  async.Poller
	table table.Model
	width int
	// now is the time AGE counts back from.
	now func() time.Time
	raw []k8s.Namespace
	// shown are the namespaces behind the table's rows after the <all>
	// row, in row order (see rowName).
	shown []k8s.Namespace
	// health is the last list answer: an error over earlier rows is a stale
	// view, one before any rows is the body.
	health stale.Health
	loaded bool
	bodyH  int
	filter filter.Model
	// session decorates the commands the body spells out (a refusal's
	// can-i) as the root decorates the footer's.
	session kubectl.Session
	// pending is the row a Restore asked for, held until the first list.
	pending pendingRow
	// current is the namespace the session is in, "" for all of them; the
	// first list puts the cursor on it unless placed says a Restore put it
	// somewhere already.
	current string
	placed  bool
	// prompt is up while RBAC forbids listing namespaces; recent are the
	// namespaces it offers besides the client's own.
	prompt prompt
	recent []string

	selectKey  key.Binding
	watchKey   key.Binding
	refreshKey key.Binding
	filterKey  key.Binding
}

// Option configures New.
type Option func(options) options

type options struct {
	clock   async.Clock
	now     func() time.Time
	recent  []string
	current string
	session kubectl.Session
}

// WithSession decorates the kubectl commands the view spells out in its
// body for s, the session the root decorates footer commands for.
func WithSession(s kubectl.Session) Option {
	return func(o options) options {
		o.session = s
		return o
	}
}

// WithClock arms the refresh ticks on clock instead of real timers; tests
// pass an asynctest.Clock and fire the ticks themselves.
func WithClock(clock async.Clock) Option {
	return func(o options) options {
		o.clock = clock
		return o
	}
}

// WithRecent names the namespaces this session has used, most recent
// first. When RBAC forbids listing namespaces the view offers them, after
// the kubeconfig context's, under a prompt to type any other.
func WithRecent(names ...string) Option {
	return func(o options) options {
		o.recent = append(slices.Clone(o.recent), names...)
		return o
	}
}

// WithNow measures AGE from now instead of the wall clock, so tests pin
// the ages they show.
func WithNow(now func() time.Time) Option {
	return func(o options) options {
		o.now = now
		return o
	}
}

// WithCurrent names the namespace the session is in ("" for all of
// them): the cursor starts on its row.
func WithCurrent(namespace string) Option {
	return func(o options) options {
		o.current = namespace
		return o
	}
}

// New constructs the namespaces view. With a client its first list is
// already under way: Init sends it.
func New(client *k8s.Client, opts ...Option) Model {
	o := options{now: time.Now}
	for _, opt := range opts {
		o = opt(o)
	}
	poll := async.NewPoller(async.New(), async.Config{
		Timeout: listTimeout,
		Enabled: client != nil,
		Clock:   o.clock,
	})
	if client != nil {
		poll, _ = poll.Begin()
	}

	t := table.New(table.WithFocused(true), table.WithHeight(20))
	t.SetStyles(styles.Table())

	m := Model{
		client:     client,
		poll:       poll,
		table:      t,
		now:        o.now,
		filter:     filter.New(),
		session:    o.session,
		recent:     o.recent,
		current:    o.current,
		selectKey:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select")),
		watchKey:   key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "watch")),
		refreshKey: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		filterKey:  key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
	}
	m.table = m.laidOut()
	return m
}

// Init sends the first list, as a refresh tick would.
func (m Model) Init() tea.Cmd {
	if !m.poll.Busy() {
		return nil
	}
	return m.list(k8s.FromCache())
}

// list asks for the namespaces under the poller's current Token.
func (m Model) list(opts ...k8s.ListOption) tea.Cmd {
	c := m.client
	return async.Run(m.poll.Token(), m.poll.Timeout(), func(ctx context.Context) ([]k8s.Namespace, error) {
		return c.ListNamespaces(ctx, opts...)
	})
}

// Update handles size, refresh, selection and forwards keystrokes to the table.
func (m Model) Update(msg tea.Msg) (views.View, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// msg.Height is already the body height (root model adjusts it).
		m.bodyH, m.width = msg.Height, msg.Width
		m.filter.SetWidth(msg.Width)
		m.table = m.laidOut()
		m.table = columns.WithHeight(m.table, max(m.tableHeight(), minTableRows))
	case async.TickMsg:
		var due bool
		if m.poll, due = m.poll.Due(msg); due {
			return m, m.list(k8s.FromCache())
		}
		return m, nil
	case async.Result[[]k8s.Namespace]:
		return m.onList(msg)
	case tea.PasteMsg:
		if next, cmd, consumed := m.feedPrompt(msg); consumed {
			return next, cmd
		}
		next, cmd, _ := m.feedFilter(msg)
		return next, cmd
	case tea.KeyPressMsg:
		if next, cmd, consumed := m.feedPrompt(msg); consumed {
			return next, cmd
		}
		if next, cmd, consumed := m.feedFilter(msg); consumed {
			return next, cmd
		}
		if next, cmd, handled := m.handleKey(msg); handled {
			return next, cmd
		}
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// onList takes a list reply meant for this view. Done arms the next tick,
// so its Cmd must reach Bubble Tea even when the list failed. A failure
// keeps the earlier rows under a stale banner and is said once.
func (m Model) onList(msg async.Result[[]k8s.Namespace]) (views.View, tea.Cmd) {
	if !m.poll.Accept(msg.Token) {
		return m, nil
	}
	var next, said tea.Cmd
	m.poll, next = m.poll.Done(msg.Token, msg.Err)
	m.health, said = m.health.Fold(msg.Err)
	m.loaded = true
	if msg.Err != nil {
		m = m.enterPrompt(msg.Err)
		m.table = columns.WithHeight(m.table, max(m.tableHeight(), minTableRows))
		return m, tea.Batch(next, said)
	}
	m.prompt = prompt{}
	m.table = columns.WithHeight(m.table, max(m.tableHeight(), minTableRows))
	m.raw = msg.Value
	m, gone := m.withRows().landPending()
	return m.onCurrent(), tea.Batch(next, said, gone)
}

// handleKey reports handled when the key matched a binding.
func (m Model) handleKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	switch {
	case key.Matches(msg, m.filterKey):
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Open()
		return m.withRows(), cmd, true
	case key.Matches(msg, m.watchKey):
		if m.client == nil {
			return m, nil, true
		}
		var cmd tea.Cmd
		m.poll, cmd = m.poll.WithEnabled(!m.poll.Enabled())
		return m, tea.Batch(cmd, views.WatchToggled(m.poll)), true
	case key.Matches(msg, m.refreshKey) && m.client != nil:
		var ok bool
		if m.poll, ok = m.poll.Begin(); !ok {
			return m, func() tea.Msg {
				return views.StatusMsg{Level: status.Info, Text: "refresh already running"}
			}, true
		}
		return m, m.list(), true
	case key.Matches(msg, m.selectKey) && m.loaded:
		name, ok := m.cursorName()
		if !ok {
			return m, nil, false
		}
		if m.table.Cursor() == 0 {
			name = ""
		}
		return m, func() tea.Msg { return views.NamespaceSelectedMsg{Namespace: name} }, true
	}
	return m, nil, false
}

// Title implements views.View. Stable routing name.
func (m Model) Title() string { return "namespaces" }

// Command implements views.View. k4s polls rather than holding a watch
// open, so the command has no --watch.
func (m Model) Command() kubectl.Cmd {
	return kubectl.New("get", "namespaces")
}

// Help implements views.View. The w hint is the refresh cadence.
func (m Model) Help() []key.Binding {
	if m.prompt.on {
		return m.promptHelp()
	}
	watch := m.watchKey
	watch.SetHelp("w", m.poll.Hint())
	return []key.Binding{m.selectKey, m.filterKey, watch, m.refreshKey}
}

// CapturesKeys implements views.View: the open filter and the namespace
// prompt take every key.
func (m Model) CapturesKeys() bool { return m.filter.IsOpen() || m.prompt.focused() }

// Close implements views.View. No streaming resources held.
func (m Model) Close() error { return nil }
