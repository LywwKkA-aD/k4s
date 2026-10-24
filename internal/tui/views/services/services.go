// Package services is the services list view: kubectl-style columns (TYPE,
// CLUSTER-IP, EXTERNAL-IP, PORT(S)), Enter to describe, 'l' to tail the
// logs of the pods behind a service and 'f' to port-forward it.
//
// The list refreshes through an async.Poller; row actions resolve through
// async.Run under an InFlight guard. The view keeps a views.State, so Esc
// from describe or logs brings it back as it was left.
package services

import (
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
	"github.com/LywwKkA-aD/k4s/internal/tui/styles"
	"github.com/LywwKkA-aD/k4s/internal/tui/views"
)

const (
	minTableRows = 5

	// A list of every namespace can be large; it gets more time than one
	// namespace before the poller counts it as slow.
	namespaceTimeout     = 5 * time.Second
	allNamespacesTimeout = 15 * time.Second
)

// Model is the services list view scoped to a namespace ("" = all).
type Model struct {
	client    *k8s.Client
	namespace string
	clock     async.Clock
	// session decorates the commands the body spells out (a refusal's
	// can-i) as the root decorates the footer's.
	session kubectl.Session

	table table.Model
	raw   []k8s.Service
	// shown are the services behind the table's rows, in row order. The
	// rows hold cleaned text, so a row action reads its raw name here.
	shown []k8s.Service
	// health is the last list answer: an error over earlier rows is a stale
	// view, one before any rows is the body.
	health stale.Health
	loaded bool
	bodyH  int
	width  int
	filter filter.Model

	// tok is the view's mint: the poller runs under its first Token, each
	// row action under a Next one.
	tok  async.Token
	poll async.Poller
	acts async.InFlight
	// logsFor is the row the logs request in flight was made for.
	logsFor views.ResourceRef
	// pendingKey is the row a restored State selected, until the first
	// list arrives to put the cursor on it; pendingCursor is where the
	// cursor goes if that row is gone.
	pendingKey    string
	pendingCursor int

	selectKey  key.Binding
	logsKey    key.Binding
	watchKey   key.Binding
	refreshKey key.Binding
	filterKey  key.Binding
	forwardKey key.Binding
}

// Option changes how New builds the view.
type Option func(Model) Model

// WithClock arms the refresh ticks and the slow-logs notice on c instead
// of the real clock, so tests drive time by hand.
func WithClock(c async.Clock) Option {
	return func(m Model) Model {
		m.clock = c
		return m
	}
}

// WithSession decorates the kubectl commands the view spells out in its
// body for s, the session the root decorates footer commands for.
func WithSession(s kubectl.Session) Option {
	return func(m Model) Model {
		m.session = s
		return m
	}
}

// New constructs a services view. With a client the first load is under
// way, and Init sends it.
func New(client *k8s.Client, namespace string, opts ...Option) Model {
	m := Model{
		client:     client,
		namespace:  namespace,
		clock:      async.RealClock{},
		table:      columns.Apply(newTable(), 0, specs(namespace == ""), nil),
		filter:     filter.New(),
		tok:        async.New(),
		selectKey:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "describe")),
		logsKey:    key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "tail all pods")),
		forwardKey: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "port-forward")),
		filterKey:  key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		// Help labels w with the poller's cadence.
		watchKey:   key.NewBinding(key.WithKeys("w")),
		refreshKey: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
	}
	for _, opt := range opts {
		m = opt(m)
	}
	m.poll = async.NewPoller(m.tok, async.Config{
		Enabled: client != nil,
		Timeout: listTimeout(namespace),
		Clock:   m.clock,
	})
	if client != nil {
		m.poll, _ = m.poll.Begin()
	}
	return m
}

func listTimeout(namespace string) time.Duration {
	if namespace == "" {
		return allNamespacesTimeout
	}
	return namespaceTimeout
}

// newTable is an empty table in the list's styles; columns.Apply gives
// it its columns.
func newTable() table.Model {
	t := table.New(table.WithFocused(true), table.WithHeight(20))
	t.SetStyles(styles.Table())
	return t
}

// specs are the columns of `kubectl get services`. The IPs are never cut
// short of a whole IPv4 address: CLUSTER-IP leaves the screen first,
// then EXTERNAL-IP, AGE, TYPE and NAMESPACE; NAME and PORT(S) stay.
func specs(showNamespace bool) []columns.Spec {
	out := make([]columns.Spec, 0, 7)
	if showNamespace {
		out = append(out, columns.Spec{Title: "NAMESPACE", Min: 9, Flex: 1, Drop: 1})
	}
	return append(out,
		columns.Spec{Title: "NAME", Min: 12, Flex: 2},
		columns.Spec{Title: "TYPE", Min: 9, Flex: 1, Drop: 2},
		columns.Spec{Title: "CLUSTER-IP", Min: 15, Drop: 5},
		columns.Spec{Title: "EXTERNAL-IP", Min: 15, Flex: 1, Drop: 4},
		columns.Spec{Title: "PORT(S)", Min: 10},
		columns.Spec{Title: "AGE", Min: 5, Drop: 3},
	)
}

// laidOut is the table with the shown services laid out for the screen.
func (m Model) laidOut() table.Model {
	showNamespace := m.namespace == ""
	return columns.Apply(m.table, m.width, specs(showNamespace), toRows(m.shown, showNamespace))
}

// Init sends the first load; a view without a client has none.
func (m Model) Init() tea.Cmd {
	if !m.poll.Busy() {
		return nil
	}
	return m.list(k8s.FromCache())
}

// Title implements views.View. Stable routing name.
func (m Model) Title() string { return "services" }

// Command implements views.View. k4s polls rather than holding a watch
// open, so the command has no --watch.
func (m Model) Command() kubectl.Cmd {
	if m.namespace == "" {
		return kubectl.New("get", "services", "-A")
	}
	return kubectl.New("get", "services", "-n", m.namespace)
}

// Help implements views.View. The w binding is labelled with the refresh
// cadence: the footer has no --watch, so this is where watch state shows.
func (m Model) Help() []key.Binding {
	watch := m.watchKey
	watch.SetHelp("w", m.poll.Hint())
	return []key.Binding{m.selectKey, m.logsKey, m.forwardKey, m.filterKey, watch, m.refreshKey}
}

// CapturesKeys implements views.View.
func (m Model) CapturesKeys() bool { return m.filter.IsOpen() }

// Close implements views.View. The view holds no stream or goroutine; a
// reply still in flight is dropped by its Token.
func (m Model) Close() error { return nil }
